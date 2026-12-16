package frontend

import (
	"testing"
)

func TestOpenByKeyRoutesEachOverlayKey(t *testing.T) {
	tests := []struct {
		name, input string
		viewer      viewerKind
	}{
		{"context", "\x1b[99;6u", viewerContext},
		{"quota", "\x1b[117;6u", viewerQuota},
		{"checkpoints", "\x1b[107;6u", viewerCheckpoints},
		{"agents", "\x1b[97;6u", viewerAgents},
		{"sessions", "\x1b[106;6u", viewerSessions},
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
