package crush

import (
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
)

// promptRows is the /prompts screen: the system prompt, wrapped.
func promptRows(p rowtext.Paint, text string, width int) []string {
	var rows []string

	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			rows = append(rows, "")

			continue
		}

		for _, wrapped := range rowtext.Wrap(line, width) {
			rows = append(rows, p.Do(rowtext.TokenText, wrapped))
		}
	}

	return rows
}
