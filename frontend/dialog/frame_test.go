package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestRenderIsRectangular(t *testing.T) {
	palette := style.Palette{style.Primary: "#aa00ff", style.Secondary: "#0000ff"}
	lines := Render(palette, 30, Frame{Title: "Commands", Parts: []string{"one\ntwo"}, Help: " esc cancel"})

	if len(lines) != 7 {
		t.Fatalf("rows = %d, want 7: border, title, blank, two body rows, help, border", len(lines))
	}

	for _, line := range lines {
		if w := ansi.StringWidth(line); w != 30 {
			t.Errorf("row width %d, want 30: %q", w, ansi.Strip(line))
		}
	}

	plain := ansi.Strip(lines[1])
	if !strings.Contains(plain, "Commands ╱╱") {
		t.Errorf("title row = %q, want title then ╱ fill", plain)
	}

	if !strings.HasPrefix(ansi.Strip(lines[0]), "╭") || !strings.HasSuffix(ansi.Strip(lines[6]), "╯") {
		t.Errorf("corners missing:\n%s", ansi.Strip(strings.Join(lines, "\n")))
	}
}

func TestTitleLine(t *testing.T) {
	tests := []struct {
		name  string
		title string
		width int
		want  string
	}{
		{name: "fill", title: "Models", width: 10, want: "Models ╱╱╱"},
		{name: "exact", title: "Models", width: 6, want: "Models"},
		{name: "cut", title: "Models", width: 4, want: "Mod…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ansi.Strip(TitleLine(style.Palette{}, tt.title, tt.width)); got != tt.want {
				t.Errorf("TitleLine = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPlace(t *testing.T) {
	tests := []struct {
		anchor string
		x, y   int
	}{
		{"", 40, 10},
		{"top-left", 0, 0},
		{"bottom-right", 80, 20},
		{"top-center", 40, 0},
	}

	for _, tt := range tests {
		if x, y := Place(tt.anchor, area(100, 30), 20, 10); x != tt.x || y != tt.y {
			t.Errorf("Place(%q) = %d,%d, want %d,%d", tt.anchor, x, y, tt.x, tt.y)
		}
	}
}

func TestFrameAddsOneBlankAfterTitle(t *testing.T) {
	tests := []struct {
		name  string
		parts []string
	}{
		{"plain body", []string{"body"}},
		{"body that starts with its own blank row", []string{"\nbody"}},
		{"a leading empty part", []string{"", "body"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := Render(style.Palette{}, 20, Frame{Title: "Title", Parts: tt.parts})

			if len(lines) != 5 {
				t.Fatalf("rows = %d, want 5: border, title, one blank, body, border", len(lines))
			}

			if strings.Trim(ansi.Strip(lines[2]), "│ ") != "" || !strings.Contains(ansi.Strip(lines[3]), "body") {
				t.Errorf("want one blank row between title and body:\n%s", ansi.Strip(strings.Join(lines, "\n")))
			}
		})
	}
}
