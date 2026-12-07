package crush

import (
	"fmt"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
	"github.com/8-six/pig-crush/extensions/crush-shared/value"

	"github.com/8-six/pig-crush/extensions/crush/internal/shell"
)

// bashBody lists the operations a command performs, then its output. A command of one plain program, or one that cannot
// be read, shows the output only. Heredoc contents show under their step.
func bashBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	command := value.As[string](args["command"])

	steps := shell.Parse(command)
	if len(steps) == 0 || len(steps) == 1 && steps[0].Kind == shell.KindRun {
		return cards.Output(p, args, r)
	}

	var rows []string

	for _, s := range steps {
		op := "  "
		if s.Op != "" && s.Op != ";" {
			op = fmt.Sprintf("%-2s", s.Op)
		}

		indent := "  " + strings.Repeat("  ", s.Depth)
		head := p.Do(rowtext.TokenDim, op) + " " + p.Do(rowtext.TokenAccent, fmt.Sprintf("%-6s", s.Kind)) + " "
		rows = append(rows, indent+head+p.Do(rowtext.TokenText, s.Detail))

		if s.Content != "" {
			for _, row := range numbered(p, cards.SplitRows(s.Content), 1) {
				rows = append(rows, indent+"     "+row)
			}
		}
	}

	if strings.TrimSpace(r.Text) == "" {
		return rows
	}

	return append(append(rows, ""), cards.SplitRows(r.Text)...)
}
