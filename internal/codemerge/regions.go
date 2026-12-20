package codemerge

import (
	"fmt"
	"strings"
)

type editRegion struct{ beginEnd, endStart int }

func editRegions(source string) ([]editRegion, error) {
	regions := []editRegion{}
	depth, start := 0, 0
	for _, position := range boundary.FindAllStringIndex(source, -1) {
		if Begin.MatchString(source[position[0]:position[1]]) {
			if depth == 0 {
				start = position[1]
			}
			depth++
		} else {
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("存在未配对的 End 编辑边界")
			}
			if depth == 0 {
				regions = append(regions, editRegion{start, position[0]})
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("存在未配对的 Begin 编辑边界")
	}
	return regions, nil
}

// MergeChecked 对多个编辑区逐段合并；无法确定对应关系时拒绝拼接。
func MergeChecked(framework, code string) (string, error) {
	if strings.TrimSpace(code) == "" {
		return framework, nil
	}
	// 含 package 的框架中，只有辅助类的回复仍是编辑片段，不能删除测试入口。
	complete := full.MatchString(code)
	if strings.Contains(framework, "package ") && !strings.Contains(code, "package ") && !public.MatchString(code) {
		complete = false
	}
	if complete {
		return strings.TrimSpace(code), nil
	}
	original, err := editRegions(framework)
	if err != nil {
		return "", err
	}
	if len(original) == 0 {
		return strings.TrimSpace(code), nil
	}
	reply, err := editRegions(code)
	if err != nil {
		return "", err
	}
	if len(original) > 1 && len(reply) != len(original) {
		return "", fmt.Errorf("原文件有 %d 个编辑区，回复未明确给出对应的 %d 段；请输出完整文件，不能只把片段塞入第一个编辑区", len(original), len(original))
	}
	if len(reply) > 0 && len(reply) != len(original) {
		return "", fmt.Errorf("回复编辑区数量 %d 与原文件 %d 不符，请输出完整文件", len(reply), len(original))
	}
	var out strings.Builder
	last := 0
	for i, r := range original {
		body := code
		if len(reply) > 0 {
			body = code[reply[i].beginEnd:reply[i].endStart]
		}
		lines := strings.Split(dedent(body), "\n")
		for j, line := range lines {
			if strings.TrimSpace(line) != "" {
				lines[j] = "    " + line
			}
		}
		out.WriteString(framework[last:r.beginEnd])
		out.WriteByte('\n')
		out.WriteString(strings.Join(lines, "\n"))
		out.WriteByte('\n')
		last = r.endStart
	}
	out.WriteString(framework[last:])
	return out.String(), nil
}
