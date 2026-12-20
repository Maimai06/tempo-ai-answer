package codemerge

import (
	"net/url"
	"regexp"
	"strings"
)

const javaLiteral = `"(?:[^"\\]|\\.)*"`
const javaValue = `(?:` + javaLiteral + `|[A-Za-z_$][A-Za-z0-9_$]*)`

var jdbcCall = regexp.MustCompile(`(?s)\bDriverManager\s*\.\s*getConnection\s*\(\s*(` + javaValue + `)\s*,\s*(` + javaValue + `)\s*,\s*(` + javaValue + `)\s*\)`)
var jdbcMethod = regexp.MustCompile(`(?s)(?:private|public)\s+static\s+Connection\s+getConnection\s*\(\s*\)\s*\{.*?\breturn\s+[A-Za-z_$][A-Za-z0-9_$]*\s*;\s*\}`)
var jdbcDriver = regexp.MustCompile(`Class\s*\.\s*forName\s*\(\s*(` + javaLiteral + `)\s*\)`)

func boundLiteral(source, value string) []string {
	if strings.HasPrefix(value, `"`) {
		return []string{value[1 : len(value)-1]}
	}
	binding := regexp.MustCompile(`\b` + regexp.QuoteMeta(value) + `\s*=\s*(` + javaLiteral + `)`)
	out := []string{}
	for _, m := range binding.FindAllStringSubmatch(source, -1) {
		out = append(out, m[1][1:len(m[1])-1])
	}
	return out
}

// JDBCSecrets 提取连接调用使用的 URL、账号与密码值，供请求前统一脱敏。
func JDBCSecrets(source string) []string {
	values := []string{}
	for _, call := range jdbcCall.FindAllStringSubmatch(source, -1) {
		for _, value := range call[1:] {
			values = append(values, boundLiteral(source, value)...)
		}
	}
	return values
}

type jdbcConfig struct {
	driver, dsn, user, password string
	start, end                  int
}

func readJDBCConfig(source string) (jdbcConfig, bool) {
	position := jdbcMethod.FindStringIndex(source)
	if position == nil {
		return jdbcConfig{}, false
	}
	method := source[position[0]:position[1]]
	call := jdbcCall.FindStringSubmatch(method)
	driver := jdbcDriver.FindStringSubmatch(method)
	if call == nil || driver == nil || JavaStructureIssue(method) != "" {
		return jdbcConfig{}, false
	}
	parts := make([]string, 3)
	for i, arg := range call[1:] {
		values := boundLiteral(method, arg)
		if len(values) != 1 {
			return jdbcConfig{}, false
		}
		parts[i] = values[0]
	}
	return jdbcConfig{driver: driver[1], dsn: parts[0], user: parts[1], password: parts[2], start: position[0], end: position[1]}, true
}

// RepairJDBCConnection 只复用调用方已核实通过、且指向同一数据库和用户的参考配置。
// 不尝试密码，也不修改 SQL 业务方法；无法证明目标一致时保留原文件。
func RepairJDBCConnection(target, reference string) (string, bool) {
	a, ok := readJDBCConfig(target)
	if !ok {
		return target, false
	}
	b, ok := readJDBCConfig(reference)
	if !ok || a.driver != b.driver || a.user != b.user {
		return target, false
	}
	if !strings.HasPrefix(a.dsn, "jdbc:") || !strings.HasPrefix(b.dsn, "jdbc:") {
		return target, false
	}
	x, err := url.Parse(strings.TrimPrefix(a.dsn, "jdbc:"))
	if err != nil || x.Host == "" {
		return target, false
	}
	y, err := url.Parse(strings.TrimPrefix(b.dsn, "jdbc:"))
	if err != nil {
		return target, false
	}
	if x.Scheme != y.Scheme || x.Host != y.Host || x.Path != y.Path || x.User != nil || y.User != nil {
		return target, false
	}
	if a.dsn == b.dsn && a.password == b.password {
		return target, false
	}
	return target[:a.start] + reference[b.start:b.end] + target[a.end:], true
}
