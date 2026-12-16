package frontend

import (
	"strconv"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/layout"
)

func TestCapturingOverlayHidesTheDockLines(t *testing.T) {
	lines := []string{"---", "/work", "0.0%/128k (auto)"}
	s := session{
		dock:    nodes{{id: "dock", node: fe.Lines{Lines: lines}}},
		overlay: nodes{{id: "overlay.1", node: fe.Overlay{Lines: []string{"Context"}}}},
	}

	if rows, _ := s.dockView(80); len(rows) != 0 {
		t.Errorf("capturing overlay drew the dock lines: %q", rows)
	}

	s.overlay = nodes{{id: "overlay.2", node: fe.Overlay{NonCapturing: true, Lines: []string{"note"}}}}
	if rows, _ := s.dockView(80); len(rows) != len(lines) {
		t.Errorf("non-capturing overlay hid the dock lines: %q", rows)
	}
}

func TestEmptyEditorShowsStartingUntilSendable(t *testing.T) {
	s := session{dock: nodes{{id: "editor", node: fe.Editor{}}}}

	rows, _ := s.dockView(80)
	if got := ansi.Strip(rows[0]); !strings.Contains(got, "> Starting...") {
		t.Errorf("row = %q, want the starting placeholder before PiG takes input", got)
	}

	s.dock = nodes{{id: "editor", node: fe.Editor{Sendable: true}}}

	rows, _ = s.dockView(80)
	if got := ansi.Strip(rows[0]); !strings.Contains(got, "> Ready") {
		t.Errorf("row = %q, want the ready placeholder once the editor is sendable", got)
	}
}

func TestDockedOverlaySpansComposer(t *testing.T) {
	for _, columns := range []int{40, 60, 120, 200} {
		t.Run(strconv.Itoa(columns), func(t *testing.T) {
			geo := layout.Compute(columns, 40, 10)
			inner := geo.Editor.W - 2
			o := fe.Overlay{
				Anchor: dockedAnchor, Width: inner,
				Lines: []string{" Questions " + strings.Repeat("╱", inner-11), "", " question"},
			}
			s := session{overlay: nodes{{node: o}}}

			got, ok := s.dockedOverlay()
			if !ok {
				t.Fatal("overlay did not replace the composer")
			}

			for _, row := range dialog.Overlay(nil, got, dialog.Area{W: columns, Rows: 40}).Lines {
				if width := ansi.StringWidth(row); width != geo.Editor.W {
					t.Errorf("row width = %d, composer width = %d: %q", width, geo.Editor.W, row)
				}
			}
		})
	}
}
