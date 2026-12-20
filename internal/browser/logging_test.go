package browser

import (
	"bytes"
	"log"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/dom"
)

func TestBrowserLoggingIgnoresOnlyTopLayerNotification(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(previous) })
	logBrowserError("unhandled node event %T", &dom.EventTopLayerElementsUpdated{})
	if output.Len() != 0 {
		t.Fatal(output.String())
	}
	logBrowserError("unhandled node event %T", &dom.EventChildNodeRemoved{})
	logBrowserError("target connection failed: %s", "fixture failure")
	logBrowserError("other event error %T", &dom.EventTopLayerElementsUpdated{})
	for _, want := range []string{"EventChildNodeRemoved", "fixture failure", "other event error"} {
		if !strings.Contains(output.String(), want) {
			t.Fatalf("lost actionable browser error %q: %s", want, output.String())
		}
	}
}
