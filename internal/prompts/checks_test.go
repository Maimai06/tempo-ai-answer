package prompts

import (
	"github.com/Maimai06/tempo-ai-answer/internal/core"
	"strings"
	"testing"
)

func TestCodeChecksExplainOutputOwnershipAndReferencePunctuation(t *testing.T) {
	step := core.Step{Info: core.QuestionInfo{Codes: []core.Code{{Path: "readme.txt", Code: "others’shoes don't"}}}}
	checks := CodeChecks(core.NewSnapshot(step))
	for _, want := range []string{"测试程序", "重复打印", "U+2019", "分隔符"} {
		if !strings.Contains(checks, want) {
			t.Fatalf("missing %q in %s", want, checks)
		}
	}
}

func TestLongDescriptionKeepsRequirementsAtEnd(t *testing.T) {
	step := core.Step{Description: strings.Repeat("背景", 4000) + "\n# 编程要求\n必须保留这个关键要求\n# 测试说明\n最后说明"}
	prompt := Code(core.NewSnapshot(step), "", 1)
	if !strings.Contains(prompt, "必须保留这个关键要求") || !strings.Contains(prompt, "最后说明") {
		t.Fatal("requirements were truncated")
	}
}
