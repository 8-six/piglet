package pigprune

import (
	"fmt"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/cards"
	"github.com/8-six/piglin/extensions/pig-kit/reportscreen"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-prune/internal/engine"
)

// showResults lists the pruned results. The piglin frontend knows the screen by its title and shows its own instead.
func showResults(ctx sdk.Context, p *engine.State) error {
	if !ctx.HasUI() {
		return nil
	}

	paint := cards.Painter(ctx)

	return reportscreen.Open(ctx, "Pruned results", paint, resultRows(paint, p.Pruned()))
}

func resultRows(p rowtext.Paint, pruned []engine.Pruned) []string {
	if len(pruned) == 0 {
		return []string{p.Do(rowtext.TokenMuted, "Nothing is pruned.")}
	}

	rows := make([]string, 0, len(pruned)+2) //nolint:mnd // the gap and the help
	for _, call := range pruned {
		rows = append(rows, rowtext.Cut(p.Do(rowtext.TokenText, callText(call))+"  "+
			p.Do(rowtext.TokenMuted, call.ID), reportscreen.Width))
	}

	return append(rows, "", p.Do(rowtext.TokenMuted, "/prune restore <id> brings one back."))
}

// callText names a pruned call, its target and its size.
func callText(call engine.Pruned) string {
	return strings.TrimSpace(call.Tool+" "+call.Target) + fmt.Sprintf(", %s tokens", engine.Short(call.Tokens))
}
