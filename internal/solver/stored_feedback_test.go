package solver

import (
	"context"
	"github.com/Maimai06/tempo-ai-answer/internal/core"
	"strings"
	"testing"
)

func TestFirstPromptUsesExistingFailureAndRepairsTrailingBrace(t *testing.T) {
	step := codeStep()
	step.Info.Codes[0].Code += "\n}"
	step.Trials = []core.Trial{{Actual: "Main.java:9: error: extra brace", Expected: "ok", Passed: false}}
	platform := &fakePlatform{step: step}
	provider := &fakeAI{answers: []string{"```java\npublic class Main {}\n```"}}
	engine := Engine{Platform: platform, AI: provider}
	ok, err := engine.Solve(context.Background(), "one", 1)
	if !ok || err != nil || platform.writes != 1 {
		t.Fatal(ok, err, platform.writes)
	}
	if !strings.Contains(provider.prompts[0], "平台已有评测记录") || !strings.Contains(provider.prompts[0], "Main.java:9") || !strings.Contains(provider.prompts[0], "唯一多余的右花括号") {
		t.Fatal("first request omitted stored failure or repair notice")
	}
	if platform.step.Info.Codes[0].Code != step.Info.Codes[0].Code {
		t.Fatal("mutated platform snapshot")
	}
}

func TestMalformedJavaNeverReachesPlatform(t *testing.T) {
	platform := &fakePlatform{step: codeStep()}
	provider := &fakeAI{answers: []string{"```java\npublic class Main {} }\n```", "```java\npublic class Main {}\n```"}}
	engine := Engine{Platform: platform, AI: provider, MaxRetry: 1}
	ok, err := engine.Solve(context.Background(), "one", 1)
	if !ok || err != nil || platform.writes != 1 {
		t.Fatal(ok, err, platform.writes)
	}
	if !strings.Contains(provider.prompts[1], "Java 结构检查未通过") {
		t.Fatal("retry lacks preflight issue")
	}
}
