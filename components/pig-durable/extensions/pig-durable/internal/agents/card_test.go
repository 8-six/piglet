package agents

import (
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/subagent"
)

func plain(_, text string) string { return text }

func TestReportRows_ShowsOnlyTheHeadAndTheBody(t *testing.T) {
	report := subagent.Report(subagent.Snapshot{ID: "m-x-1", Mode: "m", Status: subagent.Done, Result: "body"}, 0)
	got := reportRows(plain, report)
	all := strings.Join(got, "\n")

	if !strings.Contains(got[0], "m-x-1 · done in <1s · 0 turns") || !strings.Contains(all, "body") {
		t.Errorf("rows = %v", got)
	}

	if strings.Contains(all, subagent.OutputOpen) || strings.Contains(all, "untrusted") {
		t.Errorf("the model's framing reached the card: %v", got)
	}

	if !slices.Equal(reportRows(plain, " "), []string{emptyText}) || len(reportRows(plain, "a\nb")) != 2 {
		t.Error("other texts are wrong")
	}

	if headRow("Subagent x") != "Subagent x" {
		t.Error("a short head was changed")
	}
}

func TestCardResolver_OnlyForAgentTools(t *testing.T) {
	other := &sdk.ToolRenderers{}
	next := func() *sdk.ToolRenderers { return other }

	if cardResolver("read", next) != other {
		t.Error("another tool was taken over")
	}

	card := cardResolver(subagent.ToolAgent, next)
	text := sdk.ToolRenderResult{Content: []map[string]any{{"type": "text", "text": "boom\n"}, {"type": "image"}}}

	rows, err := card.Result(sdk.Context{}, text, sdk.ToolRenderResultOptions{}, sdk.ToolRenderContext{IsError: true}, 80)
	if err != nil || !slices.Equal(rows, []string{"boom"}) {
		t.Errorf("error rows = %v, %v", rows, err)
	}

	if got := progressRows(plain, "a\nb"); len(got) != 2 {
		t.Errorf("progress = %v", got)
	}
}
