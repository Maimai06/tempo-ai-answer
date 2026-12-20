package solver

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Maimai06/tempo-ai-answer/internal/core"
	"github.com/Maimai06/tempo-ai-answer/internal/prompts"
)

// choiceProgress 只缓存平台已明确返回的逐题判定，避免重试把正确题改错或重复选择已判错的选项。
type choiceProgress struct {
	confirmed map[int]string
	rejected  map[int][]string
}

func newChoiceProgress(items []core.Choice) *choiceProgress {
	p := &choiceProgress{confirmed: map[int]string{}, rejected: map[int][]string{}}
	for i, q := range items {
		if !q.Passed {
			continue
		}
		letters := choiceLetters(q)
		if letters != "" {
			p.confirmed[i] = letters
		}
	}
	return p
}
func (p *choiceProgress) apply(letters []string) {
	for i, answer := range p.confirmed {
		if i < len(letters) {
			letters[i] = answer
		}
	}
}
func (p *choiceProgress) observe(items []core.Choice, result core.Result) {
	for i, q := range items {
		for _, trial := range result.Trials {
			if string(trial.ID) != string(q.ID) {
				continue
			}
			letters := choiceLetters(q)
			if trial.Passed && letters != "" {
				p.confirmed[i] = letters
				delete(p.rejected, i)
			} else {
				delete(p.confirmed, i)
				known := false
				for _, old := range p.rejected[i] {
					known = known || old == letters
				}
				if letters != "" && !known {
					p.rejected[i] = append(p.rejected[i], letters)
				}
			}
			break
		}
	}
}
func (p *choiceProgress) feedback(items []core.Choice) string {
	lines := []string{}
	for i, q := range items {
		if answer, ok := p.confirmed[i]; ok {
			lines = append(lines, fmt.Sprintf("第%d题：%s 已通过，保留该答案。", i+1, answer))
			continue
		}
		for _, answer := range p.rejected[i] {
			lines = append(lines, fmt.Sprintf("第%d题：%s 已被平台判错，不要再次使用同组选项。", i+1, answer))
		}
		if len(p.rejected[i]) > 0 && strings.Contains(prompts.HTMLText(q.Title), "System.out.") {
			lines = append(lines, fmt.Sprintf("第%d题是程序执行题：先逐轮核对循环变量与累加次数，循环退出后继续执行剩余语句，算出最终输出再对应选项。", i+1))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "【平台已确认的逐题结果】\n" + strings.Join(lines, "\n")
}

func choiceLetters(q core.Choice) string {
	letters := ""
	for _, part := range strings.Split(q.Answer, ",") {
		index, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || index < 0 || index >= len(q.Content) || index >= 6 {
			return ""
		}
		letters += string(rune('A' + index))
	}
	return letters
}
