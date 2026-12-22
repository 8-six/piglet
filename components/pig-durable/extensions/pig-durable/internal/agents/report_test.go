package agents

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
)

func TestReport_Card(t *testing.T) {
	details := map[string]any{
		subagent.DetailID: "explore-MQM3QE6WT4TCZOQT-1", subagent.DetailMode: "explore",
		subagent.DetailStatus: "done", subagent.DetailTurns: float64(1), subagent.DetailSeconds: float64(3),
		subagent.DetailResult: strings.Repeat("a line\n", 12),
	}

	rows := reportCard(nil, details, sdk.MessageRenderOptions{}, 80)
	head := rows[0]

	if !strings.Contains(head, "Subagent explore  explore-MQM3…-1 · done in 3s · 1 turn") {
		t.Fatalf("head = %q", head)
	}

	if got := rows[len(rows)-1]; !strings.Contains(got, "4 more lines") {
		t.Fatalf("last row = %q", got)
	}

	if len(reportCard(nil, details, sdk.MessageRenderOptions{Expanded: true}, 80)) != 13 {
		t.Fatal("an expanded card shows the whole reply")
	}

	details[subagent.DetailError] = "a long failure that has to wrap in a narrow terminal"

	for _, row := range reportCard(nil, details, sdk.MessageRenderOptions{}, 30)[1:] {
		if rowtext.Visible(row) > 30 {
			t.Errorf("row is wider than the screen: %q", row)
		}
	}
}

func TestReportRows_KeepTheFramingOut(t *testing.T) {
	text := subagent.Report(subagent.Snapshot{
		ID: "explore-MQM3QE6WT4TCZOQT-1", Mode: "explore", Status: subagent.Done, Turns: 1, Result: "found it",
	}, 0)
	plain := func(_, s string) string { return s }

	got := strings.Join(reportRows(plain, text), "\n")
	if got != "Subagent explore-MQM3…-1 (explore) done after <1s, 1 turn\n\nfound it" {
		t.Fatalf("rows = %q", got)
	}
}
