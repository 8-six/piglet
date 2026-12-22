package trufflecore

import (
	"slices"

	"github.com/8-six/truffle/extensions/pig-kit/cards"
	"github.com/8-six/truffle/extensions/pig-kit/reportscreen"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// extensionCommands are the names of the slash commands extensions registered, nil when PiG did not answer.
func extensionCommands(ctx sdk.Context) []string {
	infos, err := ctx.GetCommands()
	if err != nil {
		return nil
	}

	return commandNames(infos)
}

// commandNames keeps the names of the extension commands, leaving out prompt templates and skills.
func commandNames(infos []sdk.CommandInfo) []string {
	names := []string{}

	for _, info := range infos {
		if info.Source == "extension" {
			names = append(names, info.Name)
		}
	}

	return names
}

// overlayCommand opens the frontend's overlay for title by showing it the marker overlay that reportTitle reads, or
// says where the overlay lives when there is no frontend to draw it.
func overlayCommand(live *state, title string) sdk.CommandFunc {
	return func(ctx sdk.Context, _ string) error {
		if !ctx.HasUI() || ctx.Mode() == rpcMode {
			ctx.Notify(title+": this overlay needs the interactive frontend.", "info")

			return nil
		}

		live.write(ctx)

		p := cards.Painter(ctx)

		live.mu.Lock()
		todos := slices.Clone(live.todos)
		live.mu.Unlock()

		return reportscreen.Open(ctx, title, p, overlayRows(p, title, todos))
	}
}
