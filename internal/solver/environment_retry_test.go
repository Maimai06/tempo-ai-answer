package solver

import (
	"context"
	"github.com/Maimai06/tempo-ai-answer/internal/core"
	"strings"
	"testing"
)

type environmentRetryPlatform struct {
	fakePlatform
	repairs int
}

func (p *environmentRetryPlatform) RepairCodeEnvironment(_ context.Context, s core.Step) (core.Step, string, error) {
	if len(s.Trials) == 0 || !strings.Contains(s.Trials[0].Actual, "Access denied") {
		return s, "", nil
	}
	p.repairs++
	prepared := core.NewSnapshot(s).Step()
	prepared.Info.Codes[0].Code = strings.ReplaceAll(prepared.Info.Codes[0].Code, "ENV_OLD", "ENV_VERIFIED")
	return prepared, "VERIFIED_ENV_REPAIR", nil
}
func (p *environmentRetryPlatform) Evaluate(_ context.Context, _ string, codes []core.Code) (core.Result, error) {
	p.writes++
	p.submitted = append(p.submitted, append([]core.Code(nil), codes...))
	if p.writes == 1 {
		return core.Result{Trials: []core.Trial{{Actual: "java.sql.SQLException: Access denied for user"}}}, nil
	}
	return core.Result{Passed: true}, nil
}
func TestAuthenticationFailureCanRepairVerifiedEnvironmentWithinSameRun(t *testing.T) {
	step := codeStep()
	step.Info.Codes[0].Code = "// ENV_OLD\n" + step.Info.Codes[0].Code
	platform := &environmentRetryPlatform{fakePlatform: fakePlatform{step: step}}
	provider := &fakeAI{answers: []string{"```java\nfirst();\n```", "```java\nfixed();\n```"}}
	engine := Engine{Platform: platform, AI: provider, MaxRetry: 1}
	ok, err := engine.Solve(context.Background(), "one", 1)
	if !ok || err != nil || platform.writes != 2 || platform.repairs != 1 {
		t.Fatal(ok, err, platform.writes, platform.repairs)
	}
	framework := strings.Split(provider.prompts[1], "【上次提交未通过，请修正】")[0]
	if !strings.Contains(framework, "ENV_VERIFIED") || strings.Contains(framework, "ENV_OLD") {
		t.Fatal("retry did not use verified environment baseline")
	}
	if !strings.Contains(provider.prompts[1], "first();") || !strings.Contains(provider.prompts[1], "Access denied") {
		t.Fatal("actual failed submission and feedback were lost")
	}
	if !strings.Contains(platform.step.Info.Codes[0].Code, "ENV_OLD") {
		t.Fatal("mutated original platform data")
	}
}
