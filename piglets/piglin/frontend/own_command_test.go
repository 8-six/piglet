package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestOwnCommandKey_OpensOurScreen(t *testing.T) {
	for name, tt := range map[string]struct {
		text, popup, input string
		want               viewerKind
	}{
		"typed":           {text: "/hotkeys ", input: "\r", want: viewerKeys},
		"resume":          {text: "/resume", input: "\r", want: viewerSessions},
		"picked":          {text: "/hot", popup: "→ hotkeys   Show keyboard shortcuts", input: "\r", want: viewerKeys},
		"another command": {text: "/h", popup: "→ handoff", input: "\r"},
		"another key":     {text: "/hotkeys", input: "x"},
		"a message":       {text: "about /hotkeys", input: "\r"},
	} {
		t.Run(name, func(t *testing.T) {
			s, h := testSession(t)
			ed := fe.Editor{Text: tt.text, Sendable: true}
			s.dock.apply(fe.Op{Kind: fe.Insert, ID: "editor", Node: ed})

			if tt.popup != "" {
				s.dock.apply(fe.Op{Kind: fe.Insert, ID: "dock.below", Index: 1, Node: fe.Lines{Lines: []string{tt.popup}}})
			}

			got := s.ownCommandKey(tt.input, ed)
			if got != (tt.want != viewerNone) || s.viewer != tt.want || got != (len(h.edits) == 1) {
				t.Errorf("took = %v, viewer %v, edits %v", got, s.viewer, h.edits)
			}
		})
	}
}
