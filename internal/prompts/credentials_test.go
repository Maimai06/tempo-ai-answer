package prompts

import (
	"github.com/Maimai06/tempo-ai-answer/internal/core"
	"strings"
	"testing"
)

func TestJDBCCredentialsRedactAndRestore(t *testing.T) {
	source := `String url="jdbc:mysql://private.invalid/lab";
String account="sample-account";String password="sample-password";
DriverManager.getConnection(url,account,password);
// feedback also contains sample-account and sample-password
`
	protected := ProtectCredentials(source)
	for _, secret := range []string{"private.invalid", "sample-account", "sample-password"} {
		if strings.Contains(protected.Text, secret) {
			t.Fatal("connection value leaked")
		}
	}
	beforeNote := strings.Split(protected.Text, "\n\n连接配置")[0]
	if protected.Restore(beforeNote) != source {
		t.Fatal("local restoration changed the source")
	}
	if ProtectCredentials("class A {}").Text != "class A {}" {
		t.Fatal("unrelated code changed")
	}
}

func TestHiddenLookupHintUsesActualVariables(t *testing.T) {
	hidden := false
	step := core.Step{EvaluationTimes: 1, Trials: []core.Trial{{Visible: &hidden}}, Info: core.QuestionInfo{Codes: []core.Code{{Path: "Search.java", Code: `if (text.indexOf(marker) != -1) { System.out.println(text.substring(0,text.lastIndexOf(other))); }`}}}}
	hints := CodeChecks(core.NewSnapshot(step))
	if !strings.Contains(hints, "最后定位目标改为条件中检查的 marker") {
		t.Fatal(hints)
	}
	step.EvaluationTimes = 0
	if strings.Contains(CodeChecks(core.NewSnapshot(step)), "最后定位目标改为") {
		t.Fatal("unrun hidden test was treated as a prior failure")
	}
	step.Trials = nil
	if strings.Contains(CodeChecks(core.NewSnapshot(step)), "最后定位目标改为") {
		t.Fatal("speculative rewrite on a task without hidden failure")
	}
}
