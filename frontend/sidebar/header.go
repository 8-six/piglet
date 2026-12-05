package sidebar

import (
	"fmt"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
	headerFixed = 6 // cells of the wordmark and the spaces layout.Header puts around the details
	separators  = 3 // cells of a " • " between two details
)

// HeaderDetails are the parts of the compact header after the wordmark: branch, git status and working directory, the
// language server error count, and the context percentage. The header joins them with bullets; width is the header's.
func HeaderDetails(p style.Palette, f fe.Footer, live Live, width int) []string {
	var rest []string

	if errs := lspErrors(live.LSPs); errs > 0 {
		rest = append(rest, p.Fg(style.Error, fmt.Sprintf("E%d", errs)))
	}

	if !f.ContextUsage.Unknown {
		rest = append(rest, p.Fg(style.FgSubtle, fmt.Sprintf("%d%%", int(f.ContextUsage.Percent))))
	}

	branch := ""

	if f.GitBranch != "" {
		branch = p.Fg(style.FgSubtle, f.GitBranch)
		if marks := gitMarks(p, live.Git); marks != "" {
			branch += " " + marks
		}

		branch += " "
	}

	room := width - headerFixed - ansi.StringWidth(branch)
	for _, part := range rest {
		room -= separators + ansi.StringWidth(part)
	}

	where := branch + p.Fg(style.FgMoreSubtle, ShortenPath(f.Cwd, homeDir(), room))

	return append([]string{where}, rest...)
}

func lspErrors(lsps []LSP) int {
	total := 0
	for _, lsp := range lsps {
		total += lsp.Errors
	}

	return total
}
