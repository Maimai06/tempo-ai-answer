// Package prompts 按原始题目生成中文提示词，不读写提交副本。
package prompts

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/Maimai06/tempo-ai-answer/internal/codemerge"
	"github.com/Maimai06/tempo-ai-answer/internal/core"
)

var images = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)(?:\{\{[^}]*\}\})?`)
var breaks = regexp.MustCompile(`(?i)<br\s*/?>|</(?:p|div|pre)\s*>`)
var tags = regexp.MustCompile(`<[^>]+>`)
var spaces = regexp.MustCompile(`[ \t]+\n`)
var newlines = regexp.MustCompile(`\n{3,}`)
var rawCode = regexp.MustCompile(`(?is)<xmp\b[^>]*>(.*?)</xmp\s*>`)

// HTMLText 去掉题干 HTML，保留 xmp 原始代码中的比较符与泛型及段落换行。
func HTMLText(s string) string {
	// 平台用 xmp 包裹未经 HTML 转义的 Java，须先保护原文再清理外围标签。
	s = rawCode.ReplaceAllStringFunc(s, func(block string) string {
		return html.EscapeString(rawCode.FindStringSubmatch(block)[1])
	})
	s = breaks.ReplaceAllString(s, "\n")
	s = tags.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = spaces.ReplaceAllString(s, "\n")
	return strings.TrimSpace(newlines.ReplaceAllString(s, "\n\n"))
}

// TypeName 返回选择题类型的中文名称。
func TypeName(t string) string {
	switch t {
	case "single_choice":
		return "单选题"
	case "multiple_choice":
		return "多选题"
	case "judge":
		return "判断题"
	}
	return "选择题"
}

// Select 生成逐题选择题提示词及重试反馈。
func Select(items []core.Choice, feedback string) string {
	p := []string{"下面是一组实训选择题，请作答。", ""}
	for i, q := range items {
		p = append(p, fmt.Sprintf("【第%d题】（%s）", i+1, TypeName(q.Type)), HTMLText(q.Title))
		for j, opt := range q.Content {
			p = append(p, fmt.Sprintf("%c. %s", 'A'+j, HTMLText(opt)))
		}
		p = append(p, "")
	}
	p = append(p, "【作答要求】", "1. 严格按下面的格式输出，每题一行，不要解释、不要复述题目：", "   1. B", "   2. AC", "2. 多选题写多个字母（如 AC），单选题只写一个字母，判断题 A=正确、B=错误。", "3. 题号必须和上面的题号一致，每题都要作答，不能漏。")
	if feedback != "" {
		p = append(p, "", "【上次作答有错，请注意】", feedback)
	}
	return strings.Join(p, "\n")
}

// Code 只使用原始快照生成编程题提示词。
func Code(snapshot core.Snapshot, feedback string, seq int) string {
	s := snapshot.Step()
	head := "下面是一道新的实训编程题，请只针对这一题作答，忽略之前对话里的其它题目。"
	if seq > 0 {
		head = fmt.Sprintf("（本次连续对话的第 %d 题）", seq) + head
	}
	desc := compactDescription(strings.TrimSpace(images.ReplaceAllString(s.Description, "")))
	p := []string{head, "", "【课程】" + s.Course, "【关卡】" + s.Title, "", "【题目说明】", desc, ""}
	editable := codemerge.EditableCodeIndexes(s.Info.Codes)
	targets := map[int]bool{}
	for _, i := range editable {
		targets[i] = true
	}
	for i, c := range s.Info.Codes {
		if targets[i] {
			p = append(p, "【待补全代码："+c.Path+"】", "```java", c.Code, "```", "")
		} else {
			p = append(p, "【参考文件（保持原样）："+c.Path+"】", "```text", c.Code, "```", "")
		}
	}
	visible := []core.Trial{}
	for _, t := range s.Trials {
		if (t.Visible == nil || *t.Visible) && t.Expected != "" {
			visible = append(visible, t)
		}
	}
	if len(visible) > 0 {
		p = append(p, "【测试数据】")
		for i, t := range visible {
			input := t.Input
			if input == "" {
				input = "（无）"
			}
			p = append(p, fmt.Sprintf("  用例%d: 输入=%s | 预期输出=%s", i+1, input, t.Expected))
		}
		if strings.HasSuffix(visible[0].Expected, "\n") {
			p = append(p, "  注意：预期输出的**最后一行也有换行**，请所有行都用 System.out.println，不要用 System.out.print。")
		} else {
			p = append(p, "  注意：预期输出的**最后一行没有换行**，最后一行请用 System.out.print。")
		}
		p = append(p, "")
	}
	if len(editable) > 1 {
		p = append(p, fmt.Sprintf("【输出要求】本关有 %d 个文件，请分别输出每个文件的完整内容。", len(editable)), "格式严格如下（每个文件一段，路径必须与下面完全一致，不要用 ``` 包裹）：")
		for _, i := range editable {
			p = append(p, "===FILE: "+s.Info.Codes[i].Path+"===", "（这里放该文件的完整代码）", "")
		}
		p = append(p, shared...)
		p = append(p, "4. 每个文件的 public class 名必须与文件名一致。")
	} else {
		p = append(p, "【输出要求】", "1. 直接输出完整的、可编译运行的 Java 代码，不要解释、不要客套话。")
		p = append(p, shared...)
		p = append(p, "4. 只用一个 ```java 代码块输出最终代码。")
	}
	for _, i := range editable {
		c := s.Info.Codes[i]
		if strings.HasSuffix(strings.ToLower(c.Path), ".java") {
			if issue := codemerge.JavaStructureIssue(c.Code); issue != "" {
				p = append(p, "【已有代码结构损坏，优先修复】"+c.Path+"："+issue,
					"上述保存代码本身已不能编译。本次允许对 Begin/End 外导致该结构错误的括号作最小修复；这条优先于上面的默认保留规则。保留 package、导入、测试入口与公共接口，不得把全部实现仅塞进第一个编辑区。请输出修复后的完整文件。")
			}
		}
	}
	if len(editable) < len(s.Info.Codes) {
		p = append(p, "只输出待补全代码文件。参考文件及其中的测试入口、输出逻辑、数据必须保持原样，不要重复实现测试程序已经完成的打印。")
	}
	if feedback != "" {
		p = append(p, "", "【上次提交未通过，请修正】", feedback)
	}
	return strings.Join(p, "\n")
}

// WithPreviousSubmission 将评测反馈与实际提交对应，原始框架仍由快照独立生成。
func WithPreviousSubmission(feedback, previous string) string {
	if previous == "" {
		return feedback
	}
	previous = boundedReply(previous)
	return feedback + "\n\n【上次实际提交，仅用于定位错误】\n" + previous + "\n请结合以上实际提交修正错误；本轮仍须按原始待补全代码及文件范围输出。"
}
