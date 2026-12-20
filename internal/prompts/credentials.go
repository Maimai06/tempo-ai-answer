package prompts

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Maimai06/tempo-ai-answer/internal/codemerge"
)

// ProtectedPrompt 在请求前隐藏 JDBC 连接配置，收到回复后仅在本机恢复占位符。
type ProtectedPrompt struct {
	Text         string
	replacements []string
}

// ProtectCredentials 同时处理 getConnection 的字面量及局部变量初始化值。
func ProtectCredentials(prompt string) ProtectedPrompt {
	values := map[string]bool{}
	for _, value := range codemerge.JDBCSecrets(prompt) {
		if value != "" {
			values[value] = true
		}
	}
	ordered := make([]string, 0, len(values))
	for value := range values {
		ordered = append(ordered, value)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if len(ordered[i]) == len(ordered[j]) {
			return ordered[i] < ordered[j]
		}
		return len(ordered[i]) > len(ordered[j])
	})
	protected := ProtectedPrompt{Text: prompt}
	prefix := "__TEMPO_DB_SECRET_"
	for strings.Contains(prompt, prefix) {
		prefix = "_" + prefix
	}
	for i, value := range ordered {
		token := fmt.Sprintf("%s%d__", prefix, i+1)
		protected.Text = strings.ReplaceAll(protected.Text, value, token)
		protected.replacements = append(protected.replacements, token, value)
	}
	if len(ordered) > 0 {
		protected.Text += "\n\n连接配置中的 TEMPO_DB_SECRET 占位符会在本机恢复，请原样保留占位符，不要猜测或展开真实值。"
	}
	return protected
}

// Restore 只还原本次请求创建的占位符，不向外部服务传输原值。
func (p ProtectedPrompt) Restore(answer string) string {
	if len(p.replacements) == 0 {
		return answer
	}
	return strings.NewReplacer(p.replacements...).Replace(answer)
}
