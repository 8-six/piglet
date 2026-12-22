package pigquota

import (
	"strings"
	"time"

	"github.com/8-six/truffle/extensions/pig-kit/cards"
	"github.com/8-six/truffle/extensions/pig-kit/reportscreen"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// reportTitle heads the /quota report. A frontend with its own quota screen knows the report by it.
const reportTitle = "Quota"

// quotaCommand is /quota: the current provider's plan usage, or every provider's when the current one has none, in a
// report overlay, or as a notice where no overlay can be drawn.
func quotaCommand(kept *published) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		quotas := kept.Of(ctx.ModelProvider())
		if len(quotas) == 0 {
			quotas = kept.Of("")
		}

		p := cards.Painter(ctx)
		rows := reportRows(p, quotas, time.Now(), reportscreen.Width)

		if !ctx.HasUI() || ctx.Mode() == "rpc" {
			ctx.Notify(reportTitle+"\n"+strings.Join(rows, "\n"), "info")

			return nil
		}

		return reportscreen.Open(ctx, reportTitle, p, rows)
	}
}
