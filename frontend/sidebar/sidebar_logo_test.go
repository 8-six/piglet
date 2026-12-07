package sidebar

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestLogoByHeight(t *testing.T) {
	tests := []struct {
		name     string
		height   int
		wantRows int
	}{
		{name: "short sidebar gets the one-line form", height: 29, wantRows: 2},
		{name: "tall sidebar gets the stacked form", height: 30, wantRows: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := plain(logoLines(palette(), 29, tt.height, "0.9.5"))
			if len(lines) != tt.wantRows {
				t.Fatalf("got %d rows, want %d:\n%s", len(lines), tt.wantRows, strings.Join(lines, "\n"))
			}

			for _, line := range lines {
				if ansi.StringWidth(line) > 29 {
					t.Errorf("row %q is wider than 29", line)
				}
			}
		})
	}
}

func TestLogoHasNoCrushOrTag(t *testing.T) {
	for _, height := range []int{20, 40} {
		text := strings.Join(plain(logoLines(palette(), 29, height, "0.9.5")), "\n")

		for _, banned := range []string{"Charm", "CRUSH", "Crush", "PiG"} {
			if strings.Contains(text, banned) {
				t.Errorf("height %d: logo contains %q", height, banned)
			}
		}
	}
}

func TestBigLogoSpellsPIG(t *testing.T) {
	lines := plain(logoLines(palette(), 29, 40, "0.9.5"))
	if got, want := lines[1], "█▀▀▀▄ ▀█▀ ▄▀▀▀▀"; got != want {
		t.Errorf("first letter row = %q, want %q", got, want)
	}

	if !strings.HasSuffix(lines[0], "0.9.5") {
		t.Errorf("meta row %q lacks the version", lines[0])
	}
}

func TestLogoHasNoDiagonalFields(t *testing.T) {
	for _, height := range []int{20, 40} {
		if text := strings.Join(plain(logoLines(palette(), 29, height, "0.9.5")), "\n"); strings.Contains(text, "╱") {
			t.Errorf("height %d: logo has diagonal fields:\n%s", height, text)
		}
	}
}
