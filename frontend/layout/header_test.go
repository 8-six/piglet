package layout

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestHeaderFitsWidth(t *testing.T) {
	details := []string{"~/Projects/pig-crush", "12%"}

	for _, width := range []int{0, 1, 4, 5, 10, 30, 80, 117} {
		line := Header(style.Palette{}, width, details)
		if got := ansi.StringWidth(line); got > width {
			t.Errorf("width %d: header is %d cells: %q", width, got, line)
		}
	}
}

func TestHeaderContent(t *testing.T) {
	line := ansi.Strip(Header(style.Palette{}, 40, []string{"a", "b"}))

	if !strings.HasPrefix(line, "PIG ╱") || !strings.HasSuffix(line, "a • b") {
		t.Errorf("header = %q, want wordmark, diagonals, then details joined by bullets", line)
	}

	if got := ansi.StringWidth(line); got != 40 {
		t.Errorf("header is %d cells, want 40", got)
	}
}

func TestHeaderNarrowKeepsOnlyTheWordmark(t *testing.T) {
	if got := ansi.Strip(Header(style.Palette{}, 4, []string{"details"})); got != "PIG" {
		t.Errorf("header = %q, want the wordmark alone", got)
	}

	if got := Header(style.Palette{}, 0, nil); got != "" {
		t.Errorf("zero width header = %q", got)
	}
}

func TestHeaderWithoutDetailsFillsWithDiagonals(t *testing.T) {
	got := ansi.Strip(Header(style.Palette{}, 10, nil))

	if want := "PIG " + strings.Repeat(style.Diagonal, 6); got != want {
		t.Errorf("header = %q, want %q", got, want)
	}
}

func TestHeaderTruncatesDetailsBeforeTheWordmark(t *testing.T) {
	got := ansi.Strip(Header(style.Palette{}, 14, []string{"a-long-directory-name"}))

	if !strings.HasPrefix(got, "PIG ") || !strings.HasSuffix(got, style.Ellipsis) || ansi.StringWidth(got) != 14 {
		t.Errorf("header = %q, want the wordmark and details cut with an ellipsis in 14 cells", got)
	}
}
