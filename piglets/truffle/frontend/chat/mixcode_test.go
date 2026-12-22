package chat

import (
	"slices"
	"strings"
	"testing"
)

func TestMarkCode_WrapsFencedBlocks(t *testing.T) {
	got := markCode("a\n```Go x\nfmt\n~~~\n````\nb\n``` bad lang!\nc\n```")
	want := strings.Join([]string{
		"a", "```Go x", codeOpen + "go", "fmt", "~~~", codeClose, "````", "b", "``` bad lang!", codeOpen + "bad",
		"c", codeClose, "```",
	}, "\n")

	if got != want {
		t.Errorf("marked =\n%s", got)
	}
}

func TestMixMarkdown_FlagsCodeRows(t *testing.T) {
	c := Chat{}

	rows, code := c.mixMarkdown(40, "text\n\n```go\nx := 1\n```")
	if len(rows) != len(code) || !slices.Contains(code, true) || !slices.Contains(code, false) {
		t.Fatalf("rows = %q, code %v", rows, code)
	}

	if strings.Contains(plainText(rows), codeClose) {
		t.Error("a marker reached the screen")
	}

	if _, code = c.mixMarkdown(40, "plain"); slices.Contains(code, true) {
		t.Error("plain text is code")
	}
}
