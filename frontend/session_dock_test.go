package frontend

import (
	"strconv"
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/layout"
)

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

			for _, row := range dialog.Overlay(nil, got, columns, 40).Lines {
				if width := ansi.StringWidth(row); width != geo.Editor.W {
					t.Errorf("row width = %d, composer width = %d: %q", width, geo.Editor.W, row)
				}
			}
		})
	}
}
