package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestOwnCommandKey_OpensOurScreen(t *testing.T) {
	for name, tt := range map[string]struct {
		text, picked, input string
		want                viewerKind
	}{
		"typed":           {text: "/hotkeys ", input: "\r", want: viewerKeys},
		"resume":          {text: "/resume", input: "\r", want: viewerSessions},
		"picked":          {text: "/hot", picked: "hotkeys", input: "\r", want: viewerKeys},
		"another command": {text: "/h", picked: "handoff", input: "\r"},
		"an argument":     {text: "/provider ", picked: "login", input: "\r"},
		"another key":     {text: "/hotkeys", input: "x"},
		"a message":       {text: "about /hotkeys", input: "\r"},
	} {
		t.Run(name, func(t *testing.T) {
			s, h := testSession(t)
			ed := fe.Editor{Text: tt.text, Sendable: true}
			s.dock.apply(fe.Op{Kind: fe.Insert, ID: "editor", Node: ed})

			if tt.picked != "" {
				query, _, argument := strings.Cut(tt.text, " ")
				if argument {
					query = ""
				}

				withCompletion(s, query, 0, fe.SelectorItem{ID: "0", Label: tt.picked})
			}

			got := s.ownCommandKey(tt.input, ed)
			if got != (tt.want != viewerNone) || s.viewer != tt.want || got != (len(h.edits) == 1) {
				t.Errorf("took = %v, viewer %v, edits %v", got, s.viewer, h.edits)
			}
		})
	}
}
