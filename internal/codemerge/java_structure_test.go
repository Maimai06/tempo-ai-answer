package codemerge

import (
	"strings"
	"testing"
)

func TestJavaStructureIgnoresLiteralsAndComments(t *testing.T) {
	valid := []string{`class A { String s="} ] )"; char c='\''; /* } */ // }
void run(){ int[] a={1,2}; } }`, `class A { String x="""
} ] /* comment-like text
"""; }`}
	for _, source := range valid {
		if issue := JavaStructureIssue(source); issue != "" {
			t.Fatal(issue)
		}
	}
	invalid := []string{"class A {} }", "class A {", `class A { void m() { f(]; } }`, `class A { String x="oops; }`, `class A { /* missing`}
	for _, source := range invalid {
		if JavaStructureIssue(source) == "" {
			t.Fatalf("invalid structure accepted: %s", source)
		}
	}
}

func TestRepairOnlyUniqueTrailingExtraBrace(t *testing.T) {
	source := "package p;\npublic class A {}\nclass B {}\n}\n"
	repaired, ok := RepairTrailingJavaBrace(source)
	if !ok || JavaStructureIssue(repaired) != "" || !strings.Contains(repaired, "class B {}") {
		t.Fatal(repaired, ok)
	}
	for _, source := range []string{"class A {}", "class A {} }}", "} class A {}", "class A {"} {
		if _, ok := RepairTrailingJavaBrace(source); ok {
			t.Fatalf("unsafe repair: %s", source)
		}
	}
}

func TestMergeCheckedMapsAllRegionsAndNestedBounds(t *testing.T) {
	frame := "package p;\nclass A {\n/*****Begin*****/ old1(); /*****End*****/\n/*****Begin*****/ old2(); /*****End*****/\n}"
	answer := "/*****Begin*****/ new1(); /*****End*****/\n/*****Begin*****/ new2(); /*****End*****/"
	got, err := MergeChecked(frame, answer)
	if err != nil || strings.Contains(got, "old") || !strings.Contains(got, "new1();") || !strings.Contains(got, "new2();") {
		t.Fatal(got, err)
	}
	if _, err := MergeChecked(frame, "new1();"); err == nil {
		t.Fatal("ambiguous multi-region snippet accepted")
	}
	nested := "class A { /*****Begin*****/ old(); /*****Begin*****/ nested(); /*****End*****/ /*****End*****/ }"
	got, err = MergeChecked(nested, "/*****Begin*****/ if (true) {} /*****Begin*****/ call(); /*****End*****/ /*****End*****/")
	if err != nil || strings.Contains(got, "old();") || JavaStructureIssue(got) != "" || !strings.Contains(got, "call();") {
		t.Fatal(got, err)
	}
}

func TestAuxiliaryClassFragmentPreservesEntryPoint(t *testing.T) {
	frame := "package p; public class Main {}\n/*****Begin*****/ old(); /*****End*****/"
	got, err := MergeChecked(frame, "class Helper {}")
	if err != nil || !strings.Contains(got, "public class Main") || !strings.Contains(got, "class Helper") {
		t.Fatal(got, err)
	}
}

func TestExtractKeepsFencedCodeBeforeInnerMarker(t *testing.T) {
	body := "try {\n/*****Begin*****/\ncall();\n/*****End*****/\n} finally {}"
	if got := Extract("```java\n" + body + "\n```"); got != body {
		t.Fatalf("lost start of fenced snippet: %s", got)
	}
}
