package codemerge

import (
	"fmt"
	"strings"
)

// JavaStructureIssue 只检查字符串、注释和括号配对，不把它当作 Java 编译器。
func JavaStructureIssue(source string) string {
	type bracket struct {
		value byte
		line  int
	}
	stack := []bracket{}
	line := 1
	for i := 0; i < len(source); i++ {
		c := source[i]
		if c == '\n' {
			line++
			continue
		}
		if c == '/' && i+1 < len(source) && source[i+1] == '/' {
			for i+1 < len(source) && source[i+1] != '\n' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < len(source) && source[i+1] == '*' {
			start := line
			i += 2
			closed := false
			for i < len(source) {
				if source[i] == '\n' {
					line++
				}
				if source[i] == '*' && i+1 < len(source) && source[i+1] == '/' {
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return fmt.Sprintf("第 %d 行开始的块注释未结束", start)
			}
			continue
		}
		if c == '\'' || c == '"' {
			start := line
			quote := c
			closed := false
			textBlock := c == '"' && strings.HasPrefix(source[i:], `"""`)
			if textBlock {
				i += 2
			}
			for i++; i < len(source); i++ {
				if source[i] == '\n' {
					line++
				}
				if source[i] == '\\' {
					if i+1 < len(source) && source[i+1] == '\n' {
						line++
					}
					i++
					continue
				}
				if textBlock {
					if strings.HasPrefix(source[i:], `"""`) {
						i += 2
						closed = true
						break
					}
				} else if source[i] == quote {
					closed = true
					break
				}
			}
			if !closed {
				return fmt.Sprintf("第 %d 行开始的字符串或字符常量未结束", start)
			}
			continue
		}
		switch c {
		case '{', '(', '[':
			stack = append(stack, bracket{c, line})
		case '}', ')', ']':
			if len(stack) == 0 {
				return fmt.Sprintf("第 %d 行存在多余的 %c", line, c)
			}
			last := stack[len(stack)-1]
			want := byte('}')
			if last.value == '(' {
				want = ')'
			} else if last.value == '[' {
				want = ']'
			}
			if c != want {
				return fmt.Sprintf("第 %d 行的 %c 与第 %d 行的 %c 不匹配", line, c, last.line, last.value)
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) > 0 {
		last := stack[len(stack)-1]
		return fmt.Sprintf("第 %d 行的 %c 缺少结束括号", last.line, last.value)
	}
	return ""
}

// RepairTrailingJavaBrace 仅移除能唯一消除结构错误的末尾单个右花括号。
func RepairTrailingJavaBrace(source string) (string, bool) {
	trimmed := strings.TrimRight(source, " \t\r\n")
	if !strings.HasSuffix(JavaStructureIssue(source), "存在多余的 }") || !strings.HasSuffix(trimmed, "}") {
		return source, false
	}
	repaired := trimmed[:len(trimmed)-1] + source[len(trimmed):]
	if JavaStructureIssue(repaired) != "" {
		return source, false
	}
	return repaired, true
}
