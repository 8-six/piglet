package chat

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestCutCode_TakesFencedBlocksOut(t *testing.T) {
	text, blocks := cutCode("a\n```Go x\nfmt\n~~~\n````\nb\n  ``` bad?\n  \tc\n d")

	want := strings.Join([]string{
		"a", "```text", codeMark + "0", "```", "b", "  ```text", "  " + codeMark + "1", "  ```",
	}, "\n")
	if text != want {
		t.Errorf("text =\n%s", text)
	}

	if !slices.Equal(blocks, []codeBlock{{"go", "fmt\n~~~"}, {"", "    c\nd"}}) {
		t.Errorf("blocks = %q", blocks)
	}
}

func TestMixMarkdown_FlagsCodeRows(t *testing.T) {
	c := Chat{}

	rows, code := c.mixMarkdown(40, 40, "text\n\n```go\nx := 1\n```")
	if len(rows) != len(code) || !slices.Contains(code, 40) || !slices.Contains(code, 0) {
		t.Fatalf("rows = %q, code %v", rows, code)
	}

	if strings.Contains(plainText(rows), codeMark) {
		t.Error("a marker reached the screen")
	}

	if _, code = c.mixMarkdown(40, 40, "plain"); slices.Contains(code, 40) {
		t.Error("plain text is code")
	}
}

func TestMixMarkdown_LeavesOneBlankRowBetweenBlocks(t *testing.T) {
	c := Chat{}

	rows, _ := c.mixMarkdown(40, 40, "- a\n    - b\n\ntext\n\n```\nx\n\n\ny\n```")

	got := make([]string, 0, len(rows))

	for _, row := range rows {
		got = append(got, strings.TrimSpace(ansi.Strip(row)))
	}

	// the two blank lines of the code stay
	if want := []string{"• a", "• b", "", "text", "", "x", "", "", "y"}; !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestMixMarkdown_KeepsEveryCharacterOfWrappedCode(t *testing.T) {
	c := Chat{}

	for _, source := range []string{
		"tool run --prefix /opt/a --flag   spaced da largura inteira --last klmnopqrstuvwxyz",
		"    if x { // " + strings.Repeat("\u6f22\u5b57", 30) + " }",
		"\"" + strings.Repeat("abc  ", 40) + "\"",
	} {
		for _, width := range []int{12, 40, 76} {
			var got strings.Builder

			rows, code := c.mixMarkdown(width, width, "```sh\n"+source+"\n```")
			start := slices.Index(code, width) + 1 // the language row
			end := start + slices.Index(append(code[start:], 0), 0)

			for _, row := range rows[start:end] {
				if row == "" || ansi.StringWidth(row) > width-2*len(codePad) {
					t.Errorf("width %d: row %q", width, row)
				}

				_, _ = got.WriteString(ansi.Strip(row)) // a strings.Builder write cannot fail
			}

			if got.String() != source {
				t.Errorf("width %d: code = %q", width, got.String())
			}
		}
	}
}

func TestCodeLines_ThePanelFollowsTheText(t *testing.T) {
	c := Chat{}

	for name, tt := range map[string]struct{ line, most, want int }{
		"short code":        {line: 10, most: 200, want: maxText},
		"a long line":       {line: 120, most: 200, want: 124},
		"a line that wraps": {line: 300, most: 200, want: 200},
		"a narrow terminal": {line: 10, most: 40, want: 40},
	} {
		_, width := c.codeLines(codeBlock{source: strings.Repeat("x", tt.line)}, tt.most)
		if width != tt.want {
			t.Errorf("%s: width = %d, want %d", name, width, tt.want)
		}
	}
}
