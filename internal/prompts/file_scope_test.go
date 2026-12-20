package prompts

import (
	"github.com/Maimai06/tempo-ai-answer/internal/core"
	"strings"
	"testing"
)

func TestPromptSeparatesEditableSourcesFromReferences(t *testing.T) {
	step := core.Step{Info: core.QuestionInfo{Codes: []core.Code{{Path: "Student.java", Code: "class Student { /*****Begin*****/ /*****End*****/ }"}, {Path: "readme.txt", Code: "fixture text"}, {Path: "test.java", Code: "class test { /* fixed harness */ }"}}}}
	prompt := Code(core.NewSnapshot(step), "", 1)
	for _, want := range []string{"【待补全代码：Student.java】", "【参考文件（保持原样）：readme.txt】", "【参考文件（保持原样）：test.java】", "fixture text", "只输出待补全代码文件"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(prompt, "本关有 3 个文件") {
		t.Fatal("reference files counted as targets")
	}
	step.Info.Codes[2].Code = "class test { /*****Begin*****/ /*****End*****/ }"
	prompt = Code(core.NewSnapshot(step), "", 1)
	if !strings.Contains(prompt, "本关有 2 个文件") || !strings.Contains(prompt, "===FILE: test.java===") || strings.Contains(prompt, "===FILE: readme.txt===") {
		t.Fatal("multi-source output scope is wrong")
	}
}

func TestRetryContextIsBoundedAndIndependentOfFramework(t *testing.T) {
	if got := WithPreviousSubmission("feedback", ""); got != "feedback" {
		t.Fatal(got)
	}
	got := WithPreviousSubmission("feedback", strings.Repeat("中", 25000))
	if !strings.Contains(got, "feedback") || !strings.Contains(got, "上次实际提交") || strings.Count(got, "中") != 24000 || !strings.Contains(got, "已省略") {
		t.Fatal("retry context was lost or unbounded")
	}
}

func TestPromptDoesNotRevealHiddenTrialData(t *testing.T) {
	hidden := false
	step := core.Step{Trials: []core.Trial{{Input: "private-input", Expected: "private-output", Visible: &hidden}}}
	if strings.Contains(Code(core.NewSnapshot(step), "", 1), "private") {
		t.Fatal("hidden trial data leaked")
	}
}
