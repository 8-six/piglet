package pigprune

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestCardBody_JoinsSummaryAndResult(t *testing.T) {
	paint := func(_, text string) string { return text }

	rows := cardBody(paint, "summary", "result")
	if len(rows) != 2 || rows[0] != "summary" || rows[1] != "result" {
		t.Fatalf("cardBody = %v", rows)
	}

	if got := cardBody(paint, "", ""); len(got) != 1 || got[0] != "No output" {
		t.Fatalf("empty card = %v", got)
	}

	result := sdk.ToolRenderResult{Content: []map[string]any{
		{"type": "text", "text": "a"}, {"type": "text", "text": "b"},
	}}
	if got := resultText(result); got != "a\nb" {
		t.Fatalf("resultText = %q", got)
	}

	if got := errorRows("x\n"); len(got) != 1 || got[0] != "x" {
		t.Fatalf("errorRows = %v", got)
	}
}
