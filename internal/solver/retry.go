package solver

import (
	"fmt"
	"strings"
)

type failedSubmission struct {
	detail, submission string
	attempt            int
}

// submissionHistory 将每个已失败答案与它实际得到的反馈绑定，重复答案不能丢失原错误。
type submissionHistory map[string]failedSubmission

func submissionKey(key string) string {
	return strings.TrimSpace(strings.ReplaceAll(key, "\r\n", "\n"))
}
func (h submissionHistory) remember(key, submission, detail string, attempt int) {
	h[submissionKey(key)] = failedSubmission{detail: detail, submission: submission, attempt: attempt}
}
func (h submissionHistory) duplicate(key string) (failedSubmission, error) {
	if previous, ok := h[submissionKey(key)]; ok {
		return previous, fmt.Errorf("AI 回复与第 %d 次已失败的答案相同，已跳过重复评测", previous.attempt)
	}
	return failedSubmission{}, nil
}
func (f failedSubmission) feedback(err error) string {
	return f.detail + "\n\n" + err.Error() + "。上述反馈对应这份实际提交，请针对原错误修改；不能只重述相同答案。"
}
