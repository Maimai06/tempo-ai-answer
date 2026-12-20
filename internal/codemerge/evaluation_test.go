package codemerge

import (
	"github.com/Maimai06/tempo-ai-answer/internal/core"
	"strings"
	"testing"
)

func TestCompleteAcceptsBoundariesOutsideClassAndReferenceText(t *testing.T) {
	class := "/***** Begin *****/\nclass A {\n/***** Begin *****/\nvoid run() {}\n/***** End *****/\n}\n/***** End *****/"
	if !Complete(class, 1) {
		t.Fatal("complete class with outer End was rejected")
	}
	if !Complete("/*****Begin*****/\nclass A {}\n/*****End*****/", 1) {
		t.Fatal("single outer boundary was rejected")
	}
	if Complete("/*****End*****/\nclass A {}", 1) {
		t.Fatal("unmatched end was accepted")
	}
	answer := "===FILE: A.java===\n" + class + "\n===FILE: B.java===\nclass B {}\n===FILE: readme.txt===\nreference data, not Java"
	if !Complete(answer, 3) {
		t.Fatal("reference text was checked as Java")
	}
	if Complete(strings.Replace(class, "/***** End *****/", "", 1), 1) {
		t.Fatal("unbalanced nested boundaries were accepted")
	}
	if Complete("===FILE: A.java===\nclass A {\n===FILE: readme.txt===\ntext", 2) {
		t.Fatal("incomplete source file was accepted")
	}
}

func TestSummaryExplainsHiddenFailureWithoutLeakingItsData(t *testing.T) {
	visible, hidden := true, false
	r := core.Result{Trials: []core.Trial{{Passed: true, Visible: &visible, Expected: "ok", Actual: "ok"}, {Passed: false, Visible: &hidden, Expected: "private expected", Actual: "private actual"}}}
	passed, detail := Summarize(r)
	if passed || !strings.Contains(detail, "隐藏用例未通过") {
		t.Fatalf("misleading feedback: %s", detail)
	}
	if strings.Contains(detail, "private") {
		t.Fatal("hidden test data leaked")
	}
	r.Trials = r.Trials[:1]
	_, detail = Summarize(r)
	if !strings.Contains(detail, "平台整体评测仍未通过") {
		t.Fatalf("missing aggregate status: %s", detail)
	}
}
