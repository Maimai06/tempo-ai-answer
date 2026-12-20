package prompts

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/Maimai06/tempo-ai-answer/internal/codemerge"
	"github.com/Maimai06/tempo-ai-answer/internal/core"
)

// CodeChecks 提醒模型核对输出归属、边界与参考数据中的特殊标点，不将用例输出误当作额外打印任务。
func CodeChecks(snapshot core.Snapshot) string {
	lines := []string{"【作答前自检，仅输出要求的代码】",
		"先确定编程要求是返回值、文件等副作用，还是直接打印。可见预期输出是整个测试程序的输出，平台可能有未展示的测试程序；不要为了匹配预期而重复打印测试程序已经输出的内容。",
		"保留框架和参考文件。结合实际反馈修复原因；输出重复时先检查输出由谁产生，不要只改变打印顺序。",
		"核对空值、空字符串、查找未命中返回 -1、下标边界；分词时区分 ASCII 与 Unicode 标点，不要把相邻单词合并。",
		"线程只能启动一次；共享状态与完成通知都要检查同步，多个线程不应重复产生题目只要求一次的结束输出。"}
	for _, trial := range snapshot.Step().Trials {
		if trial.Visible != nil && !*trial.Visible && !trial.Passed && snapshot.Step().HasEvaluationFeedback() {
			lines = append(lines, "已有隐藏用例失败记录。若可见用例通过，不能因此沿用同一实现；重新核对每条要求指向的变量、查找方向和返回范围，检查题干变量命名是否矛盾，并构造能区分不同合理解释的输入。不要只修改空值检查或代码排版。")
			for _, code := range snapshot.Step().Info.Codes {
				for _, hint := range lookupTargetHints(code.Code) {
					lines = append(lines, hint)
				}
			}
			break
		}
	}
	punct := []string{}
	seen := map[rune]bool{}
	for _, code := range snapshot.Step().Info.Codes {
		if codemerge.Codable([]core.Code{code}) {
			continue
		}
		for _, r := range code.Code {
			if r > 127 && unicode.IsPunct(r) && !seen[r] && len(punct) < 6 {
				seen[r] = true
				punct = append(punct, fmt.Sprintf("%q (U+%04X)", r, r))
			}
		}
	}
	if len(punct) > 0 {
		lines = append(lines, "参考数据实际包含这些特殊标点："+strings.Join(punct, "、")+"。核对它们是否需要作为分隔符；外形相似的 ASCII 标点可能具有不同用途，不要扩大分隔符范围或修改参考数据本身。")
	}
	return strings.Join(lines, "\n")
}

func boundedReply(reply string) string {
	runes := []rune(reply)
	if len(runes) > 24000 {
		return string(runes[:24000]) + "\n（上次提交过长，后续已省略）"
	}
	return reply
}

// WithRejectedReply 保留未提交的格式错误回复，避免下一轮在缺少原文时重复生成同一错误。
func WithRejectedReply(feedback, reply string) string {
	return feedback + "\n\n【上次未通过格式检查的回复，未提交】\n" + boundedReply(reply) + "\n请修复上述回复的缺失文件、边界或结束部分。"
}

// compactDescription 在长度受限时保留末尾的编程要求与测试说明。
func compactDescription(text string) string {
	runes := []rune(text)
	if len(runes) <= 6000 {
		return text
	}
	start := len(runes) - 2500
	for _, marker := range []string{"编程要求", "任务要求"} {
		if i := strings.LastIndex(text, marker); i >= 0 {
			candidate := len([]rune(text[:i]))
			if len(runes)-candidate <= 4500 && candidate < start {
				start = candidate
			}
		}
	}
	separator := []rune("\n（中间的相关知识已省略，保留任务要求）\n")
	head := 6000 - len(separator) - (len(runes) - start)
	return string(runes[:head]) + string(separator) + string(runes[start:])
}

var lookupCondition = regexp.MustCompile(`if\s*\(\s*(\w+)\s*\.\s*indexOf\s*\(\s*(\w+)\s*\)\s*!=\s*-1\s*\)\s*\{([^{}]*)\}`)
var lastLookup = regexp.MustCompile(`(\w+)\s*\.\s*lastIndexOf\s*\(\s*(\w+)\s*\)`)

func lookupTargetHints(code string) []string {
	hints := []string{}
	for _, condition := range lookupCondition.FindAllStringSubmatch(code, -1) {
		for _, lookup := range lastLookup.FindAllStringSubmatch(condition[3], -1) {
			if condition[1] == lookup[1] && condition[2] != lookup[2] {
				hints = append(hints, fmt.Sprintf("已失败代码在检查 %s 是否包含 %s 后，却按 %s 的最后位置截取。这两种目标在可见数据中可能碰巧重合。隐藏用例已否定原实现，本轮优先尝试将该分支的最后定位目标改为条件中检查的 %s，并以两个目标不同的输入核对；不要继续仅为原定位添加 -1 保护。", condition[1], condition[2], lookup[2], condition[2]))
			}
		}
	}
	return hints
}
