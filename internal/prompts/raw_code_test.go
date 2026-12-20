package prompts

import (
	"strings"
	"testing"

	"github.com/Maimai06/tempo-ai-answer/internal/core"
)

func TestHTMLTextPreservesRawJavaInXMP(t *testing.T) {
	code := "List<String> names;\nfor (int i=0; i<3; i++) {\n    if (i > 0 && i <= 2) System.out.print(\"<br>&lt;\");\n}"
	for _, tag := range []string{"xmp", "XMP class=\"Java\""} {
		input := "<p>题目<br/></p><pre><code><" + tag + ">" + code + "</xmp></code></pre><p>选项</p>"
		got := HTMLText(input)
		if !strings.Contains(got, code) || !strings.Contains(got, "题目") || !strings.Contains(got, "选项") || strings.Contains(got, "<pre>") {
			t.Fatalf("raw Java changed: %q", got)
		}
	}
}

func TestSelectPreservesNestedLoopConditions(t *testing.T) {
	code := "int count = 0;\nfor(int i=0;i<3;i++){\n for(int j=0;j<3;j++){\n  if(j==0) continue;\n  count++;\n  break;\n }\n}\nSystem.out.println(count);"
	items := []core.Choice{{Title: "<p>程序输出：</p><pre><code><xmp>" + code + "</xmp></code></pre>", Type: "single_choice", Content: []string{"1", "3", "6", "9"}}}
	got := Select(items, "")
	if !strings.Contains(got, code) || !strings.Contains(got, "B. 3") {
		t.Fatalf("selection prompt lost code: %s", got)
	}
}
