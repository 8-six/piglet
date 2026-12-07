package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestHelpLineKeepsEsc(t *testing.T) {
	hints := []Hint{{"enter", "select"}, {"↑/↓", "choose"}, {"tab", "switch"}, {"esc", "cancel"}}

	tests := []struct {
		name    string
		width   int
		wantEsc bool
		prefix  string
	}{
		{name: "all fit", width: 60, wantEsc: true, prefix: " enter select"},
		{name: "esc moves first", width: 24, wantEsc: true, prefix: " esc cancel"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ansi.Strip(HelpLine(style.Palette{}, hints, tt.width))
			if strings.Contains(got, "esc") != tt.wantEsc || !strings.HasPrefix(got, tt.prefix) {
				t.Errorf("help = %q, want prefix %q", got, tt.prefix)
			}

			if ansi.StringWidth(got) > tt.width {
				t.Errorf("help is %d cells, want at most %d", ansi.StringWidth(got), tt.width)
			}
		})
	}
}
