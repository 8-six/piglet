package piglincore

import (
	"github.com/8-six/piglin/extensions/pig-kit/value"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// modelUnknown is the ID PiG gives the model of a session without one.
const modelUnknown = "unknown"

// checkInput holds back what the model could not answer.
func checkInput(ctx sdk.Context, data map[string]any) (any, error) {
	if needsModel(ctx.Model(), data) {
		giveBack(ctx, value.As[string](data["text"]), "Not sent: no model yet. /provider login connects a provider.")

		return map[string]any{"action": "handled"}, nil
	}

	return refuseUnknownCommand(ctx, data)
}

// needsModel reports whether data is a typed message with no model to send it to. A command keeps its own check.
func needsModel(model string, data map[string]any) bool {
	return (model == "" || model == modelUnknown) && value.As[string](data["source"]) == "interactive" &&
		!slashCommand.MatchString(value.As[string](data["text"]))
}

// giveBack puts text in the editor again, as PiG emptied it, and says why.
func giveBack(ctx sdk.Context, text, why string) {
	ctx.SetEditorText(text)
	ctx.Notify(why, "warning")
}
