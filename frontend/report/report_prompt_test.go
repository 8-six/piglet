package report

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestPromptLinesWrapAndKeepBlankLines(t *testing.T) {
	got := strings.Join(promptLines(style.Palette{}, "aa bb cc\n\ndd", 5), "|")
	if want := "aa bb|cc||dd"; got != want {
		t.Errorf("rows = %q, want %q", got, want)
	}
}
