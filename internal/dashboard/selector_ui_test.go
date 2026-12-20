package dashboard

import (
	"os/exec"
	"testing"
)

// TestSelectorInteractions 使用本机 Node DOM fixture 验证选择行为，不启动浏览器或访问平台。
func TestSelectorInteractions(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node 不可用，跳过无窗口 DOM fixture")
	}
	output, err := exec.Command(node, "testdata/selector_ui.mjs", "selector.html").CombinedOutput()
	if err != nil {
		t.Fatalf("selector UI regression: %v\n%s", err, output)
	}
	t.Log(string(output))
}
