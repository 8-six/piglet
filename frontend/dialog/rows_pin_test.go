package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestPinnedRowStar(t *testing.T) {
	var palette style.Palette

	tests := []struct {
		name string
		row  Row
		want string
	}{
		{"pinned", Row{Title: "opus", Pin: PinOn}, style.StarOn + " opus"},
		{"unpinned stays clean", Row{Title: "opus", Pin: PinOff}, "  opus"},
		{"unpinned shows a hollow star on hover", Row{Title: "opus", Pin: PinOff, Hover: true}, style.StarOff + " opus"},
		{"not pinnable has no column", Row{Title: "opus"}, "opus"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.TrimSpace(ansi.Strip(tt.row.paint(palette, 30, blurred)))
			if !strings.HasPrefix(got, strings.TrimSpace(tt.want)) {
				t.Errorf("row = %q, want prefix %q", got, tt.want)
			}
		})
	}
}
