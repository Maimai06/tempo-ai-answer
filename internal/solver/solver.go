// Package solver 编排答题与重试；只发布事件，不依赖 dashboard。
package solver

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Maimai06/tempo-ai-answer/internal/codemerge"
	"github.com/Maimai06/tempo-ai-answer/internal/core"
	"github.com/Maimai06/tempo-ai-answer/internal/prompts"
)

// Engine 依赖接口而不是网页实现，Demo 比 DryRun 有更高优先级。
type Engine struct {
	Platform     core.Platform
	AI           core.AIProvider
	Sink         core.Sink
	MaxRetry     int
	DryRun, Demo bool
	PerChat      int
	seq          int
}

func (e *Engine) log(text string) { e.Sink.Emit(core.Event{Kind: "log", Text: text}) }
func (e *Engine) result(passed *bool, detail string, step core.Step, attempt int) {
	e.Sink.Emit(core.Event{Kind: "result", Text: detail, Passed: passed, Step: &step, Attempt: attempt})
}
func (e *Engine) complete(ctx context.Context, answer string, n int) (string, error) {
	for i := 0; i < 15; i++ {
		if codemerge.Complete(answer, n) {
			return answer, nil
		}
		if provider, ok := e.AI.(core.FinalAnswerProvider); ok && provider.ResponsesAreFinal() {
			return "", errors.New("AI 回复尚未完整，未提交")
		}
		more, err := e.AI.ReadLatest(ctx)
		if err != nil {
			return "", err
		}
		if len(more) > len(answer) {
			answer = more
			continue
		}
		if err = core.Wait(ctx, 2*time.Second); err != nil {
			return "", err
		}
	}
	return "", errors.New("AI 回复尚未完整，未提交")
}

// Solve 普通重试使用不可变快照；验证过的环境配置修复单独生成新基线。
func (e *Engine) Solve(ctx context.Context, id string, seq int) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	step, err := e.Platform.GetStep(ctx, id)
	if err != nil {
		return false, err
	}
	feedback, previousSubmission := storedCodeFeedback(step)
	if helper, ok := e.Platform.(core.CodeEnvironmentProvider); ok && !e.Demo {
		prepared, notice, err := helper.RepairCodeEnvironment(ctx, step)
		if err != nil {
			return false, err
		}
		step = prepared
		if notice != "" {
			e.log(notice)
			feedback = notice + "\n" + feedback
		}
	}
	step = core.NewSnapshot(step).Step()
	for i, code := range step.Info.Codes {
		if strings.EqualFold(path.Ext(code.Path), ".java") {
			if repaired, ok := codemerge.RepairTrailingJavaBrace(code.Code); ok {
				step.Info.Codes[i].Code = repaired
				notice := "已修复保存代码末尾唯一多余的右花括号：" + code.Path + "；本轮将重新作答并验证。"
				e.log(notice)
				feedback = notice + "\n" + feedback
			}
		}
	}
	e.Sink.Emit(core.Event{Kind: "step", Step: &step, Index: seq})
	snapshot := core.NewSnapshot(step)
	if step.Type != "code" && step.Type != "select" {
		e.log("跳过：不支持的题型 " + step.Type)
		return false, nil
	}
	if step.Type == "code" && !codemerge.Codable(step.Info.Codes) {
		e.log("跳过：没有可编辑代码或属于终端操作题")
		return false, nil
	}
	if step.Type == "select" && len(step.Info.Choices) == 0 {
		e.log("跳过：没有选择题内容")
		return false, nil
	}
	round, err := e.AI.BeginQuestion(ctx)
	if err != nil {
		return false, err
	}
	e.Sink.Emit(core.Event{Kind: "round", Text: fmt.Sprintf("%d/%d", round, max(1, e.PerChat))})
	if step.Type == "code" {
		e.seq++
	}
	history := submissionHistory{}
	choices := newChoiceProgress(step.Info.Choices)
	var last error
	for attempt := 1; attempt <= e.MaxRetry+1; attempt++ {
		if err = ctx.Err(); err != nil {
			return false, err
		}
		original := snapshot.Step()
		retryFeedback := prompts.WithPreviousSubmission(feedback, previousSubmission)
		if step.Type == "select" {
			if known := choices.feedback(step.Info.Choices); known != "" {
				retryFeedback += "\n\n" + known
			}
		}
		candidate, candidateKey := "", ""
		prompt := prompts.Code(snapshot, retryFeedback, e.seq)
		if original.Type == "code" {
			prompt += "\n\n" + prompts.CodeChecks(snapshot)
		}
		editable := codemerge.EditableCodeIndexes(original.Info.Codes)
		n := len(editable)
		if original.Type == "select" {
			prompt = prompts.Select(original.Info.Choices, retryFeedback)
			n = 0
		}
		e.Sink.Emit(core.Event{Kind: "asking", Attempt: attempt, PromptLen: utf8.RuneCountInString(prompt)})
		protected := prompts.ProtectCredentials(prompt)
		answer, err := e.AI.Ask(ctx, protected.Text, n)
		if err != nil {
			last = err
			var advice interface {
				Retryable() bool
				RetryDelay(int) time.Duration
			}
			if errors.As(err, &advice) {
				if !advice.Retryable() {
					return false, err
				}
				if attempt <= e.MaxRetry {
					delay := advice.RetryDelay(attempt)
					e.log(fmt.Sprintf("AI 接口暂时不可用，等待 %s 后重试", delay))
					if err := core.Wait(ctx, delay); err != nil {
						return false, err
					}
				}
			}
			feedback = "上次 AI 调用未成功，请重新完整作答：" + err.Error()
			continue
		}
		answer = protected.Restore(answer)
		if strings.TrimSpace(answer) == "" {
			feedback = "上次未返回答案，请按要求作答。"
			continue
		}
		if original.Type == "code" {
			rawReply := answer
			answer, err = e.complete(ctx, answer, n)
			if err != nil {
				last = err
				feedback = prompts.WithRejectedReply(err.Error(), rawReply)
				continue
			}
		}
		e.Sink.Emit(core.Event{Kind: "answer", Text: answer})
		var result core.Result
		if original.Type == "select" {
			letters := codemerge.ChoiceAnswers(answer, len(original.Info.Choices))
			choices.apply(letters)
			missing := false
			lines := []string{}
			for i, lt := range letters {
				q := &original.Info.Choices[i]
				q.Answer = codemerge.Letters(lt, q.Type)
				q.Passed = false
				if q.Answer == "" {
					missing = true
				}
				for _, ch := range lt {
					if int(ch-'A') >= len(q.Content) {
						missing = true
					}
				}
				lines = append(lines, fmt.Sprintf("第%d题 → %s", i+1, lt))
			}
			e.Sink.Emit(core.Event{Kind: "generated", Text: strings.Join(lines, "\n")})
			if missing {
				feedback = "上次有题目未给出有效选项，请每题都作答。"
				continue
			}
			if e.DryRun || e.Demo {
				e.result(nil, "试运行：未提交评测", original, attempt)
				return true, nil
			}
			candidate = strings.Join(lines, "\n")
			candidateKey = "select\n" + candidate
			if previous, err := history.duplicate(candidateKey); err != nil {
				last = err
				feedback = previous.feedback(err)
				previousSubmission = previous.submission
				e.log(fmt.Sprintf("「%s」第 %d 次作答重复了已失败的答案，本次未提交；保留原评测反馈", step.Title, attempt))
				continue
			}
			previousSubmission = candidate
			result, err = e.Platform.EvaluateSelect(ctx, id, original.Info.Choices)
		} else {
			codes := original.Info.Codes
			files := codemerge.SplitMulti(answer)
			if len(editable) == 1 {
				i := editable[0]
				body := answer
				if len(files) > 0 {
					var ok bool
					body, ok = codemerge.MatchPath(files, codes[i].Path)
					if !ok {
						last = fmt.Errorf("AI 回复遗漏代码文件 %s，未提交", codes[i].Path)
						feedback = last.Error()
						continue
					}
				}
				code := codemerge.Extract(body)
				if code == "" {
					feedback = "上次没有按格式输出代码，请输出完整代码。"
					continue
				}
				codes[i].Code, err = codemerge.MergeChecked(codes[i].Code, code)
				if err != nil {
					last = err
					feedback = prompts.WithRejectedReply(err.Error(), answer)
					continue
				}
			} else {
				hit := 0
				mergeFailed := false
				for _, i := range editable {
					c := codes[i]
					if body, ok := codemerge.MatchPath(files, c.Path); ok {
						codes[i].Code, err = codemerge.MergeChecked(c.Code, codemerge.Extract(body))
						if err != nil {
							last = err
							feedback = prompts.WithRejectedReply(err.Error(), answer)
							mergeFailed = true
							break
						}
						hit++
					}
				}
				if mergeFailed {
					continue
				}
				if hit == 0 && len(files) == 0 {
					code := codemerge.Extract(answer)
					if code == "" {
						feedback = "上次没有按格式输出代码，请输出完整代码。"
						continue
					}
					i := editable[0]
					codes[i].Code, err = codemerge.MergeChecked(codes[i].Code, codemerge.StripMarks(code))
					if err != nil {
						last = err
						feedback = prompts.WithRejectedReply(err.Error(), answer)
						continue
					}
					e.Sink.Emit(core.Event{Kind: "warn", Text: "AI 未按多文件格式输出，只更新 " + codes[i].Path})
				} else if hit < len(editable) {
					last = errors.New("AI 回复未包含全部待补全代码文件，未提交")
					feedback = last.Error()
					continue
				}
			}
			submitted := []string{}
			for _, i := range editable {
				c := codes[i]
				codes[i].Code = codemerge.FixClass(codemerge.StripMarks(c.Code), c.Path)
				submitted = append(submitted, "===FILE: "+c.Path+"===\n"+codes[i].Code)
			}
			issues := []string{}
			for _, i := range editable {
				c := codes[i]
				if strings.EqualFold(path.Ext(c.Path), ".java") {
					if issue := codemerge.JavaStructureIssue(c.Code); issue != "" {
						issues = append(issues, c.Path+"："+issue)
					}
				}
			}
			if len(issues) > 0 {
				last = fmt.Errorf("Java 结构检查未通过，未提交：%s", strings.Join(issues, "；"))
				feedback = last.Error() + "。请输出完整文件，修复缺失或多余的括号；已有框架损坏时允许最小修复，不要继续保留已知错误。"
				previousSubmission = strings.Join(submitted, "\n")
				continue
			}
			candidate = strings.Join(submitted, "\n")
			candidateKey = "code\n" + candidate
			e.Sink.Emit(core.Event{Kind: "generated", Text: codes[editable[0]].Code})
			if e.DryRun || e.Demo {
				e.result(nil, "试运行：未提交评测", original, attempt)
				return true, nil
			}
			if previous, err := history.duplicate(candidateKey); err != nil {
				last = err
				feedback = previous.feedback(err)
				previousSubmission = previous.submission
				e.log(fmt.Sprintf("「%s」第 %d 次作答重复了已失败的答案，本次未提交；保留原评测反馈", step.Title, attempt))
				continue
			}
			previousSubmission = candidate
			result, err = e.Platform.Evaluate(ctx, id, codes)
		}
		if err != nil {
			return false, err
		}
		passed, detail := codemerge.Summarize(result)
		if original.Type == "select" {
			choices.observe(original.Info.Choices, result)
		}
		if original.Type == "select" && !passed {
			wrong := []string{}
			for i, q := range original.Info.Choices {
				ok := false
				for _, trial := range result.Trials {
					if string(trial.ID) == string(q.ID) && trial.Passed {
						ok = true
					}
				}
				if !ok {
					wrong = append(wrong, fmt.Sprint(i+1))
				}
			}
			detail = "上次第 " + strings.Join(wrong, ", ") + " 题答错了，请重新仔细判断。"
		}
		e.result(&passed, detail, original, attempt)
		if passed {
			return true, nil
		}
		if attempt <= e.MaxRetry {
			e.log(fmt.Sprintf("「%s」第 %d 次评测未通过，正在根据反馈重试（最多 %d 次作答）", step.Title, attempt, e.MaxRetry+1))
		}
		feedback = detail
		if feedback == "" {
			feedback = "输出与预期不一致，请检查输出格式。"
		}
		if original.Type == "code" {
			if helper, ok := e.Platform.(core.CodeEnvironmentProvider); ok {
				baseline := snapshot.Step()
				baseline.Trials = result.Trials
				prepared, notice, repairErr := helper.RepairCodeEnvironment(ctx, baseline)
				if repairErr != nil {
					return false, repairErr
				}
				if notice != "" {
					snapshot = core.NewSnapshot(prepared)
					e.log(notice)
					feedback = notice + "\n" + feedback
				}
			}
		}
		history.remember(candidateKey, previousSubmission, feedback, attempt)
		last = nil
	}
	if last != nil {
		return false, last
	}
	e.log("「" + step.Title + "」已达到重试上限，最终评测未通过")
	return false, nil
}
