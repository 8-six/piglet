package crush

import (
	"strings"
	"testing"
)

func TestPromptRowsWrapAndKeepBlankLines(t *testing.T) {
	got := strings.Join(promptRows(nil, "aa bb cc\n\ndd", 5), "|")
	if want := "aa bb|cc||dd"; got != want {
		t.Errorf("rows = %q, want %q", got, want)
	}
}
