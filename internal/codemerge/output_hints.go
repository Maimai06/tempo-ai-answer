package codemerge

import (
	"fmt"
	"strings"
	"unicode"
)

// outputHints 汇总行级缺失、额外输出与非 ASCII 标点，帮助重试定位原因而不只调整首个差异。
func outputHints(expected, actual string) []string {
	if expected == actual || expected == "" || actual == "" {
		return nil
	}
	wantLines := strings.Split(strings.TrimSuffix(expected, "\n"), "\n")
	gotLines := strings.Split(strings.TrimSuffix(actual, "\n"), "\n")
	counts := func(lines []string) map[string]int {
		out := map[string]int{}
		for _, line := range lines {
			out[line]++
		}
		return out
	}
	want, got := counts(wantLines), counts(gotLines)
	hints := []string{}
	if len(gotLines) > len(wantLines) && len(gotLines)%len(wantLines) == 0 {
		factor := len(gotLines) / len(wantLines)
		repeated := len(want) == len(got)
		for line, n := range want {
			if got[line] != n*factor {
				repeated = false
				break
			}
		}
		if repeated {
			hints = append(hints, fmt.Sprintf("实际各行的出现次数均为预期的 %d 倍。检查被测方法与测试程序是否重复打印，或多个线程是否重复发出完成通知；不要只调整打印顺序。", factor))
		}
	}
	difference := func(lines []string, a, b map[string]int) []string {
		out := []string{}
		seen := map[string]bool{}
		for _, line := range lines {
			if a[line] > b[line] && !seen[line] {
				out = append(out, line)
				seen[line] = true
			}
		}
		return out
	}
	missing, extra := difference(wantLines, want, got), difference(gotLines, got, want)
	formatLines := func(lines []string) string {
		out := []string{}
		for i, line := range lines {
			if i == 4 {
				out = append(out, "（其余已省略）")
				break
			}
			runes := []rune(line)
			if len(runes) > 120 {
				line = string(runes[:120]) + "…"
			}
			out = append(out, Repr(line))
		}
		return strings.Join(out, "、")
	}
	if len(missing) > 0 {
		hints = append(hints, "缺少输出行："+formatLines(missing))
	}
	if len(extra) > 0 {
		hints = append(hints, "多出输出行或重复次数过多："+formatLines(extra))
	}
	if len(missing) == 0 && len(extra) == 0 && len(wantLines) == len(gotLines) {
		hints = append(hints, "输出行的内容和数量相同，但顺序或行尾格式不一致；检查遍历顺序、线程调度和换行。")
	}
	punct := []string{}
	seen := map[rune]bool{}
	for _, line := range extra {
		for _, r := range line {
			if r > 127 && unicode.IsPunct(r) && !seen[r] && len(punct) < 6 {
				punct = append(punct, fmt.Sprintf("%s (U+%04X)", Repr(string(r)), r))
				seen[r] = true
			}
		}
	}
	for _, line := range missing {
		if strings.ContainsRune(line, '\'') {
			hints = append(hints, "预期缺少的输出行含 ASCII 单引号 (U+0027)；检查它是否被错误当作分隔符。ASCII 单引号与弯引号 ’ (U+2019) 是不同字符，不能只因外形相似就同时分词。")
			break
		}
	}
	if len(punct) > 0 {
		hints = append(hints, "实际多余行包含非 ASCII 标点："+strings.Join(punct, "、")+"。检查这些字符是否应作为分隔符，以及是否误用了相似标点。")
	}
	return hints
}
