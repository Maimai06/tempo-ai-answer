package solver

import (
	"github.com/Maimai06/tempo-ai-answer/internal/codemerge"
	"github.com/Maimai06/tempo-ai-answer/internal/core"
)

// storedCodeFeedback 将当前保存代码已有的实际失败记录用于第一轮，不把它计为本轮评测。
func storedCodeFeedback(step core.Step) (string, string) {
	if step.Type != "code" || !step.HasEvaluationFeedback() {
		return "", ""
	}
	failed := false
	for _, trial := range step.Trials {
		if !trial.Passed && (trial.Actual != "" || trial.Visible != nil && !*trial.Visible) {
			failed = true
			break
		}
	}
	if !failed {
		return "", ""
	}
	_, detail := codemerge.Summarize(core.Result{Trials: step.Trials})
	// 当前待补全区已完整包含保存代码；首轮不再重复附上修复前的坏框架。
	// 后续实际提交仍由 Solve 与每次评测反馈逐份绑定。
	return "【平台已有评测记录，对应保存代码，非本轮新评测】\n" + detail, ""
}
