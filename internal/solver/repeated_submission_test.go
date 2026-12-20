package solver

import (
	"context"
	"github.com/Maimai06/tempo-ai-answer/internal/core"
	"strings"
	"testing"
)

func TestRepeatedFailedSubmissionIsNotEvaluatedAgain(t *testing.T) {
	for _, step := range []core.Step{codeStep(), choiceStep()} {
		answers := []string{"```java\nfirst();\n```", "```java\nsecond();\n```", "```java\nfirst();\n```"}
		if step.Type == "select" {
			answers = []string{"1. A", "1. B", "1. a"}
		}
		platform := &fakePlatform{step: step, passAt: 99}
		provider := &fakeAI{answers: answers}
		engine := Engine{Platform: platform, AI: provider, MaxRetry: 2}
		ok, err := engine.Solve(context.Background(), "one", 1)
		if ok || err == nil || !strings.Contains(err.Error(), "相同") || platform.writes != 2 {
			t.Fatalf("type=%s ok=%t err=%v writes=%d", step.Type, ok, err, platform.writes)
		}
	}
}

func TestRejectedFinalReplyIsIncludedInNextPrompt(t *testing.T) {
	platform := &fakePlatform{step: codeStep(), passAt: 1}
	provider := finalFakeAI{fakeAI: &fakeAI{answers: []string{"class A {", "```java\nfixed();\n```"}}}
	engine := Engine{Platform: platform, AI: provider, MaxRetry: 1}
	ok, err := engine.Solve(context.Background(), "one", 1)
	if !ok || err != nil || platform.writes != 1 || !strings.Contains(provider.prompts[1], "上次未通过格式检查的回复") || !strings.Contains(provider.prompts[1], "class A {") {
		t.Fatalf("ok=%t err=%v", ok, err)
	}
}
