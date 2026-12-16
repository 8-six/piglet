package crush

import (
	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// overlayCommand opens the frontend's overlay for title by showing it the marker overlay that reportTitle reads, or
// says where the overlay lives when there is no frontend to draw it.
func overlayCommand(live *state, title string) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		if !ctx.HasUI() || ctx.Mode() == rpcMode {
			ctx.Notify(title+": this overlay needs the interactive frontend.", "info")

			return nil
		}

		live.write(ctx)

		return openReport(ctx, title, cards.Painter(ctx))
	}
}
