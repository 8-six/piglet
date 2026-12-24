package editor

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func TestPrompt_TellsTheFocusAndTheShell(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		prompt      Prompt
		first, rest string
	}{
		{Prompt{Focused: true}, "  > ", "::: "},
		{Prompt{Focused: true, Shell: true}, " ! ", "::: "},
		{Prompt{}, "::: ", "::: "},
	} {
		first, rest := ansi.Strip(tt.prompt.Row(style.Palette{}, true)), ansi.Strip(tt.prompt.Row(style.Palette{}, false))
		if !strings.HasPrefix(first, tt.first) || rest != tt.rest || ansi.StringWidth(first) != PromptCells {
			t.Errorf("%+v = %q, %q", tt.prompt, first, rest)
		}
	}
}

func TestScrolled(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a\n", MaxTextRows)
	if Scrolled(long, 0, 10, Options{}) || !Scrolled(long, len(long), 10, Options{Blocks: true}) {
		t.Error("the text scrolls with the cursor")
	}

	if !Scrolled("a\nb", 3, 10, Options{Rows: 1}) {
		t.Error("one row cannot show two")
	}
}
