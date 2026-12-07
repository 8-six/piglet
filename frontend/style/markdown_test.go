package style

import (
	"fmt"
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func TestMarkdownRendersAtWidth(t *testing.T) {
	var markdown Markdown

	theme := builtin(t, "dark")
	src := "# Title\n\nsome **bold** words that need to wrap around the edge\n\n```go\nfunc main() {}\n```\n"

	got, err := markdown.Render(theme, 20, src)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(got, "Title") || !strings.Contains(got, "main") {
		t.Errorf("render lost content: %q", got)
	}

	if strings.HasPrefix(got, "\n") || strings.HasSuffix(got, "\n") {
		t.Errorf("render not trimmed: %q", got)
	}

	again, err := markdown.Render(theme, 20, src)
	if err != nil || again != got {
		t.Errorf("second render differs: err=%v", err)
	}
}

func TestCodeHasItsOwnBackground(t *testing.T) {
	const card = "48;2;48;48;64"

	theme := builtin(t, "dark")
	theme.Colors["cardBg"] = "#303040"
	src := "run `go test` now\n\n```go\nx := 1\n```\n"

	var markdown Markdown

	got, err := markdown.Render(theme, 30, src)
	if err != nil {
		t.Fatal(err)
	}

	// once for the inline span and once per token of the block
	if strings.Count(got, card) < 2 || !strings.Contains(got, " go test ") {
		t.Errorf("code and inline code lack the card background: %q", got)
	}

	var system Markdown

	plain, err := system.Render(nil, 30, src)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(plain, "48;") {
		t.Errorf("the system palette paints a background: %q", plain)
	}
}

func TestSwitchingThemeRecolorsCode(t *testing.T) {
	var markdown Markdown

	for _, colour := range []string{"#ff0000", "#00ff00"} {
		theme := builtin(t, "dark")
		theme.Colors["syntaxKeyword"] = colour

		got, err := markdown.Render(theme, 30, "```go\nfunc f() {}\n```\n")
		if err != nil {
			t.Fatal(err)
		}

		var r, g, b int

		_, _ = fmt.Sscanf(colour, "#%02x%02x%02x", &r, &g, &b)

		if want := fmt.Sprintf("38;2;%d;%d;%d", r, g, b); !strings.Contains(got, want) {
			t.Errorf("keyword is not %s after switching: %q", colour, got)
		}
	}
}

func TestMarkdownRendersAgainWhenTheThemeChanges(t *testing.T) {
	var markdown Markdown

	src := "# Title\n"
	red := &fe.Theme{Colors: map[string]string{"accent": "#ff0000"}}
	green := &fe.Theme{Colors: map[string]string{"accent": "#00ff00"}}

	first, err := markdown.Render(red, 20, src)
	if err != nil {
		t.Fatal(err)
	}

	second, err := markdown.Render(green, 20, src)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(first, "38;2;255;0;0") || !strings.Contains(second, "38;2;0;255;0") {
		t.Errorf("heading colours: %q then %q", first, second)
	}
}

func TestMarkdownWrapsAtTheWidth(t *testing.T) {
	var markdown Markdown

	got, err := markdown.Render(nil, 12, "one two three four five six seven")
	if err != nil {
		t.Fatal(err)
	}

	for line := range strings.SplitSeq(got, "\n") {
		if ansi.StringWidth(line) > 12 {
			t.Errorf("line %q is wider than 12 cells", line)
		}
	}
}

func TestRenderPlainHasNoColoursMarksOrMargin(t *testing.T) {
	var m Markdown

	out, err := m.RenderPlain(40, "Read *the* **file**, then `go test`.")
	if err != nil {
		t.Fatal(err)
	}

	if strings.ContainsAny(out, "*\x1b") || !strings.HasPrefix(out, "Read the file") {
		t.Errorf("plain render = %q, want unmarked text at the left edge", out)
	}
}
