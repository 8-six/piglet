package chat

import (
	"cmp"
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

// toolBody is the rows as plain text: the result a tool's renderer drew (the crush extension's bodies) when there is
// one, else PiG's output. Tabs and carriage returns are resolved and no trailing blank row is kept.
func toolBody(card fe.ToolCard) []string {
	result := card.Result
	if card.Name == toolBash {
		result = bashResult(card)
	}

	text := cmp.Or(strings.Join(result, "\n"), card.Output)
	text = strings.NewReplacer("\r\n", "\n", "\r", "", "\t", "    ").Replace(text)
	text = strings.TrimRight(text, "\n ")

	if text == "" {
		return nil
	}

	return strings.Split(text, "\n")
}

// bashResult removes PiG's timing footer only when the preceding rows match the complete output.
func bashResult(card fe.ToolCard) []string {
	rows := card.Result

	output := strings.TrimRight(strings.ReplaceAll(card.Output, "\r", ""), "\n")
	if output == "" || len(rows) < 3 {
		return rows
	}

	lines := strings.Split(output, "\n")
	if len(rows) != len(lines)+2 || strings.TrimSpace(ansi.Strip(rows[len(lines)])) != "" ||
		!strings.HasPrefix(strings.TrimSpace(ansi.Strip(rows[len(lines)+1])), "Took ") {
		return rows
	}

	for i, line := range lines {
		if strings.TrimRight(ansi.Strip(rows[i]), " ") != strings.TrimRight(line, " ") {
			return rows
		}
	}

	return rows[:len(lines)]
}
