package logger

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Maimai06/tempo-ai-answer/internal/core"
)

func TestFailedEvaluationKeepsRedactedFeedback(t *testing.T) {
	dir := t.TempDir()
	var console bytes.Buffer
	logger, err := OpenWithConsole(dir, &console, "private-token")
	if err != nil {
		t.Fatal(err)
	}
	failed, passed := false, true
	logger.Consume(core.Event{Kind: "result", Passed: &failed, Text: "第 24 个字符开始不同 private-token"})
	logger.Consume(core.Event{Kind: "result", Passed: &passed, Text: "已通过"})
	logger.Consume(core.Event{Kind: "result", Text: "试运行：未提交评测"})
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "tempo.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(console.String(), "评测未通过") != 1 || strings.Contains(console.String(), "第 24") {
		t.Fatalf("unexpected console output: %s", console.String())
	}
	if !strings.Contains(string(data), "第 24 个字符开始不同") || strings.Contains(string(data), "private-token") {
		t.Fatal("missing or unredacted feedback")
	}
}
