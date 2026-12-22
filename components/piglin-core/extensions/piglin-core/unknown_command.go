package piglincore

import (
	"os"
	"regexp"
	"slices"

	"github.com/8-six/piglin/extensions/pig-kit/value"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// slashCommand is a message that starts like a command and not like a path.
var slashCommand = regexp.MustCompile(`^(/([A-Za-z][\w:.-]*))(\s|$)`)

// unknownCommand is the name after the slash when text is a command none of known, or "".
func unknownCommand(text string, known []sdk.CommandInfo) string {
	m := slashCommand.FindStringSubmatch(text)
	if m == nil || slices.ContainsFunc(known, func(c sdk.CommandInfo) bool { return c.Name == m[2] }) {
		return ""
	}

	_, err := os.Stat(m[1])
	if err == nil { // a path such as /tmp
		return ""
	}

	return m[2]
}

// refuseUnknownCommand keeps a mistyped command from the model and gives the text back. PiG runs the commands it knows
// before this event.
func refuseUnknownCommand(ctx sdk.Context, data map[string]any) (any, error) {
	text := value.As[string](data["text"])
	if value.As[string](data["source"]) != "interactive" || !slashCommand.MatchString(text) {
		return noResult()
	}

	known, err := ctx.GetCommands()
	if err != nil {
		return noResult() // PiG did not answer: the message goes on as it would without this check
	}

	name := unknownCommand(text, known)
	if name == "" {
		return noResult()
	}

	ctx.SetEditorText(text)
	ctx.Notify("Unknown command /"+name+". Type / to see the commands, ? for the keys.", "warning")

	return map[string]any{"action": "handled"}, nil
}
