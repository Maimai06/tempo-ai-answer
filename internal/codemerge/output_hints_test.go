package codemerge

import (
	"github.com/Maimai06/tempo-ai-answer/internal/core"
	"strings"
	"testing"
)

func TestOutputHintsIdentifyDuplicateSourcesAndUnicodeToken(t *testing.T) {
	for _, tc := range []struct {
		expected, actual string
		want             []string
	}{
		{"hello\ntest\n", "test\nhello\nhello\ntest\n", []string{"2 倍", "测试程序", "重复打印"}},
		{"others-1\nshoes-1\n", "others’shoes-1\n", []string{"缺少输出行", "others-1", "shoes-1", "多出输出行", "others’shoes-1", "U+2019"}},
		{"don't-1\n", "don-1\nt-1\n", []string{"U+0027", "U+2019", "不同字符"}},
		{"a\nb\n", "b\na\n", []string{"顺序"}},
	} {
		hints := strings.Join(outputHints(tc.expected, tc.actual), "\n")
		for _, want := range tc.want {
			if !strings.Contains(hints, want) {
				t.Fatalf("missing %q in %s", want, hints)
			}
		}
	}
	visible, hidden := true, false
	_, detail := Summarize(core.Result{Trials: []core.Trial{{Visible: &visible, Expected: "a\n", Actual: "a\na\n"}, {Visible: &hidden, Expected: "private", Actual: "hidden"}}})
	if !strings.HasPrefix(detail, "【输出差异诊断】") || strings.Contains(detail, "private") || strings.Contains(detail, "hidden") {
		t.Fatal(detail)
	}
	if len(outputHints("same", "same")) != 0 || len(outputHints("x", "")) != 0 {
		t.Fatal("diagnostics for equal or empty output")
	}
}
