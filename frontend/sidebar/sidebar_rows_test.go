package sidebar

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestRowGivesWayBeforeTitle(t *testing.T) {
	r := row{icon: "●", title: "gopls", desc: "starting...", extra: "E12"}

	tests := []struct {
		width int
		want  string
	}{
		{29, "● gopls starting... E12"},
		{12, "● gopls E12"},
		{8, "● g… E12"},
		{6, "● gop…"},
	}

	for _, tt := range tests {
		if got := ansi.Strip(r.render(palette(), tt.width)); got != tt.want {
			t.Errorf("width %d: got %q, want %q", tt.width, got, tt.want)
		}
	}
}
