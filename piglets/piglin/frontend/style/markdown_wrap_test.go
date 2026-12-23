package style

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestRender_WrapsUnderTheText(t *testing.T) {
	const words = "one two three four five six"

	tests := []struct {
		name, src, want string
	}{
		{"item", "- " + words, "- one two three\n  four five six"},
		{"nested", "- a\n  - " + words, "- a\n  - one two three\n    four five six"},
		{"number", "12. " + words, "12. one two three\n    four five six"},
		{"quote", "> " + words, "│ one two three\n│ four five six"},
		{"paragraph", words, "one two three four\nfive six"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var md Markdown

			got, err := md.Render(nil, 18, tt.src)
			if err != nil {
				t.Fatal(err)
			}

			if plain := ansi.Strip(got); plain != tt.want {
				t.Errorf("Render(%q) =\n%s\nwant\n%s", tt.src, plain, tt.want)
			}
		})
	}
}

func TestRender_TablesAreAsWideAsTheirContent(t *testing.T) {
	var md Markdown

	src := "| a | b |\n|---|---|\n| x | y |\n\n| a | b |\n|---|---|\n| " + strings.Repeat("long ", 12) + "| y |\n\nend"

	got, err := md.Render(nil, 40, src)
	if err != nil {
		t.Fatal(err)
	}

	rows := strings.Split(ansi.Strip(got), "\n")
	if rows[1] != "───┼───" {
		t.Errorf("a small table is stretched:\n%s", got)
	}

	for _, row := range rows {
		if ansi.StringWidth(row) > 40 {
			t.Errorf("row %q is too wide", row)
		}
	}

	if strings.Count(got, "long") != 12 || rows[len(rows)-1] != "end" {
		t.Errorf("text went missing:\n%s", got)
	}
}
