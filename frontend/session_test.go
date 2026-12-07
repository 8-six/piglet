package frontend

import (
	"testing"
)

func TestJoinRowsPlacesSegmentsAtTheirColumns(t *testing.T) {
	rows := joinRows([][]segment{{{column: 0, text: "a"}, {column: 4, text: "b"}}, nil})

	if rows[0] != "\x1b[2K\x1b[1Ga\x1b[5Gb" || rows[1] != "\x1b[2K" {
		t.Errorf("joinRows = %q", rows)
	}
}

func TestOpenByKeyRoutesEachOverlayKey(t *testing.T) {
	tests := []struct {
		name, input string
		viewer      viewerKind
	}{
		{"context", "\x1b[99;6u", viewerContext},
		{"quota", "\x1b[117;6u", viewerQuota},
		{"checkpoints", "\x1b[107;6u", viewerCheckpoints},
		{"agents", "\x1b[97;6u", viewerAgents},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &session{columns: 120, rows: 40}
			if !s.openByKey(tt.input) || s.viewer != tt.viewer {
				t.Errorf("openByKey(%q) opened %v, want %v", tt.input, s.viewer, tt.viewer)
			}
		})
	}

	if (&session{}).openByKey("x") {
		t.Error("a plain letter opened an overlay")
	}
}
