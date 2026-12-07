package crushtodo

import (
	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// Extension is the factory PiG calls. It registers the to-do tool and the session handlers that keep the list in step
// with the session branch, and draws the call as a Crush card.
func Extension() *sdk.Extension {
	e := sdk.New("crush-todo")

	a := &app{}

	e.RegisterTool(tool(a))
	onEvents(e, a)
	e.ToolRenderer(cards.Renderer(map[string]cards.Body{toolName: todoBody}))

	return e
}
