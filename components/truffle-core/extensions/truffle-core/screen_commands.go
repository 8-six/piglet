package trufflecore

import (
	"github.com/8-six/truffle/extensions/pig-kit/cards"
	"github.com/8-six/truffle/extensions/pig-kit/reportscreen"
	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// screenCommand opens one screen of the report, or prints it as notices without a UI.
func screenCommand(live *state, title string, rows func(rowtext.Paint, report, int) []string) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		p := cards.Painter(ctx)

		if !ctx.HasUI() || ctx.Mode() == rpcMode {
			r := gather(ctx, live)
			notice(ctx, title, rows(p, r, notifyWidth))

			return nil
		}

		live.write(ctx)

		return reportscreen.Open(ctx, title, p, rows(p, gather(ctx, live), screenWidth))
	}
}

// promptsCommand opens the system prompt screen, or prints it as a notice without a UI.
func promptsCommand(live *state) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		p := cards.Painter(ctx)

		if !ctx.HasUI() || ctx.Mode() == rpcMode {
			text := gather(ctx, live).Prompt.text
			notice(ctx, "Prompts", promptRows(p, text, notifyWidth))

			return nil
		}

		live.write(ctx)

		return reportscreen.Open(ctx, "Prompts", p, promptRows(p, gather(ctx, live).Prompt.text, screenWidth))
	}
}
