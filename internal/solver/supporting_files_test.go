package solver

import (
	"context"
	"github.com/Maimai06/tempo-ai-answer/internal/core"
	"strings"
	"testing"
)

type countedAI struct {
	*fakeAI
	files int
}

func (a *countedAI) Ask(ctx context.Context, prompt string, n int) (string, error) {
	a.files = n
	return a.fakeAI.Ask(ctx, prompt, n)
}

func TestSourceWithHarnessAndReadmeOnlyEditsTarget(t *testing.T) {
	step := codeStep()
	step.Info.Codes = append(step.Info.Codes, core.Code{Path: "readme.txt", Code: "input fixture"}, core.Code{Path: "test.java", Code: "public class test {}"})
	answer := "===FILE: A.java===\nclass A {\n/***** Begin *****/\nvoid run() {}\n/***** End *****/\n}\n===FILE: readme.txt===\nchanged fixture\n===FILE: test.java===\nclass Hacked {}"
	platform := &fakePlatform{step: step, passAt: 1}
	provider := &countedAI{fakeAI: &fakeAI{answers: []string{answer}}}
	engine := Engine{Platform: platform, AI: provider}
	ok, err := engine.Solve(context.Background(), "one", 1)
	if !ok || err != nil || provider.files != 1 || len(platform.submitted) != 1 {
		t.Fatalf("ok=%t err=%v count=%d", ok, err, provider.files)
	}
	for i := 1; i < 3; i++ {
		if platform.submitted[0][i] != step.Info.Codes[i] {
			t.Fatal("reference file changed")
		}
	}
	if strings.Contains(platform.submitted[0][0].Code, "Hacked") {
		t.Fatal("reference response was merged into source")
	}
}
