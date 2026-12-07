package crushagents

import (
	"strings"
	"testing"
)

func plain(_, text string) string { return text }

func TestProgressRowsKeepTheRunningTool(t *testing.T) {
	rows := progressRows(plain, "explore-1 (explore) running · 2 turn(s)\n→ grep")
	if len(rows) != 2 || rows[1] != "→ grep" {
		t.Errorf("rows = %q", rows)
	}
}

func TestReportRowsSplitTheHeaderFromTheReport(t *testing.T) {
	text := "Subagent explore-1 (explore) done after 3s, 2 turn(s).\n\nFound it.\nIn main.go.\n\nContinue it with ..."
	rows := reportRows(plain, text)

	if rows[0] != "Subagent explore-1 (explore) done after 3s, 2 turn(s)." || rows[1] != "" || rows[2] != "Found it." {
		t.Errorf("rows = %q", rows)
	}

	if rows := reportRows(plain, "  "); len(rows) != 1 || rows[0] != emptyText {
		t.Errorf("empty report = %q", rows)
	}

	if rows := reportRows(plain, "Sent to x."); len(rows) != 1 || strings.HasPrefix(rows[0], "Subagent") {
		t.Errorf("plain text = %q", rows)
	}
}
