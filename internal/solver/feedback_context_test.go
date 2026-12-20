package solver

import (
	"context"
	"strings"
	"testing"

	"github.com/Maimai06/tempo-ai-answer/internal/core"
)

type verdictPlatform struct{ fakePlatform }

func (p *verdictPlatform) Evaluate(_ context.Context, _ string, codes []core.Code) (core.Result, error) {
	p.writes++
	p.submitted = append(p.submitted, append([]core.Code(nil), codes...))
	switch p.writes {
	case 1:
		return core.Result{Message: "FIRST_SPECIFIC_FAILURE"}, nil
	case 2:
		return core.Result{Message: "SECOND_SPECIFIC_FAILURE"}, nil
	}
	return core.Result{Passed: true}, nil
}

func TestDuplicateKeepsItsOriginalVerdictAndMatchingCode(t *testing.T) {
	platform := &verdictPlatform{fakePlatform: fakePlatform{step: codeStep()}}
	provider := &fakeAI{answers: []string{"```java\nfirst();\n```", "```java\nsecond();\n```", "```java\nfirst();\n```", "```java\nfixed();\n```"}}
	engine := Engine{Platform: platform, AI: provider, MaxRetry: 3}
	ok, err := engine.Solve(context.Background(), "one", 1)
	if !ok || err != nil || platform.writes != 3 {
		t.Fatalf("ok=%t err=%v writes=%d", ok, err, platform.writes)
	}
	retry := provider.prompts[3]
	if !strings.Contains(retry, "FIRST_SPECIFIC_FAILURE") || strings.Contains(retry, "SECOND_SPECIFIC_FAILURE") || !strings.Contains(retry, "first();") || strings.Contains(retry, "second();") {
		t.Fatalf("verdict was lost or paired with the wrong code: %s", retry)
	}
}

type confirmedChoicePlatform struct {
	step        core.Step
	submissions [][]core.Choice
}

func (p *confirmedChoicePlatform) GetStep(context.Context, string) (core.Step, error) {
	return p.step, nil
}
func (*confirmedChoicePlatform) Evaluate(context.Context, string, []core.Code) (core.Result, error) {
	panic("not a code fixture")
}
func (p *confirmedChoicePlatform) EvaluateSelect(_ context.Context, _ string, choices []core.Choice) (core.Result, error) {
	p.submissions = append(p.submissions, append([]core.Choice(nil), choices...))
	result := core.Result{Passed: true}
	for i, q := range choices {
		expected := []string{"2", "1"}[i]
		passed := q.Answer == expected
		result.Passed = result.Passed && passed
		result.Trials = append(result.Trials, core.Trial{ID: q.ID, Passed: passed})
	}
	return result, nil
}
func TestChoiceRetryPreservesConfirmedAnswersAndRejectedOptions(t *testing.T) {
	step := core.Step{Type: "select", Info: core.QuestionInfo{Choices: []core.Choice{{ID: []byte(`"q1"`), Type: "single_choice", Content: []string{"a", "b", "c"}}, {ID: []byte(`"q2"`), Type: "single_choice", Content: []string{"a", "b", "c"}}}}}
	platform := &confirmedChoicePlatform{step: step}
	provider := &fakeAI{answers: []string{"1. A\n2. B", "1. C\n2. A"}}
	engine := Engine{Platform: platform, AI: provider, MaxRetry: 1}
	ok, err := engine.Solve(context.Background(), "one", 1)
	if !ok || err != nil || len(platform.submissions) != 2 || platform.submissions[1][1].Answer != "1" {
		t.Fatalf("confirmed answer regressed: ok=%t err=%v submissions=%+v", ok, err, platform.submissions)
	}
	if !strings.Contains(provider.prompts[1], "第1题：A 已被平台判错") || !strings.Contains(provider.prompts[1], "第2题：B 已通过") {
		t.Fatal("retry lacks individual platform verdicts")
	}
}

func TestChoiceRetryCanReuseConfirmedAnswersFromStep(t *testing.T) {
	step := core.Step{Type: "select", Info: core.QuestionInfo{Choices: []core.Choice{{ID: []byte(`"q1"`), Type: "single_choice", Content: []string{"a", "b", "c"}}, {ID: []byte(`"q2"`), Type: "single_choice", Content: []string{"a", "b", "c"}, Answer: "1", Passed: true}}}}
	platform := &confirmedChoicePlatform{step: step}
	provider := &fakeAI{answers: []string{"1. C"}}
	engine := Engine{Platform: platform, AI: provider}
	ok, err := engine.Solve(context.Background(), "one", 1)
	if !ok || err != nil || len(platform.submissions) != 1 || platform.submissions[0][1].Answer != "1" {
		t.Fatalf("existing confirmed answer was lost: ok=%t err=%v", ok, err)
	}
}
