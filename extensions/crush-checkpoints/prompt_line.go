package crushcheckpoints

import (
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"

	"github.com/8-six/pig-crush/extensions/crush-checkpoints/internal/store"
)

// promptLine is s on one line, at most n runes with an ellipsis marking a cut, and [store.NoPrompt] when it is empty.
func promptLine(s string, n int) string {
	line := strings.Join(strings.Fields(s), " ")
	if line == "" {
		return store.NoPrompt
	}

	return rowtext.Cut(line, n)
}
