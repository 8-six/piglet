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
		"a", "```", codeMark + "0", "```", "b", "  ```", "  " + codeMark + "1", "  ```",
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

	rows, code := c.mixMarkdown(40, "text\n\n```go\nx := 1\n```")
	if len(rows) != len(code) || !slices.Contains(code, true) || !slices.Contains(code, false) {
		t.Fatalf("rows = %q, code %v", rows, code)
	}

	if strings.Contains(plainText(rows), codeMark) {
		t.Error("a marker reached the screen")
	}

	if _, code = c.mixMarkdown(40, "plain"); slices.Contains(code, true) {
		t.Error("plain text is code")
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

			rows, code := c.mixMarkdown(width, "```sh\n"+source+"\n```")
			start := slices.IndexFunc(rows, func(row string) bool { return strings.HasSuffix(ansi.Strip(row), "sh") }) + 1
			end := start + slices.Index(rows[start:], "")

			for i, row := range rows[start:end] {
				if !code[start+i] || ansi.StringWidth(row) > width-2*len(codePad) {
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
