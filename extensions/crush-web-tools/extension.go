// Package crushwebtools is the crush-web-tools extension of pig-crush: web_search and web_fetch for every model, after
// pigpen's rpiv-web-tools. On a Claude model crush-provider-claude may run the calls with Claude Code's own WebSearch
// and WebFetch; the tools and their cards stay the same, and only the side that runs them changes.
package crushwebtools

import (
	"slices"
	"sync"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	a := &answers{}
	e := sdk.New("crush-web-tools")

	e.RegisterTool(searchTool(a))
	e.RegisterTool(fetchTool(a))
	e.ToolRenderer(cards.Renderer(map[string]cards.Body{SearchTool: cards.Output, FetchTool: cards.Output}))

	e.OnEvent(sdk.EventSessionStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		a.listen(ctx)

		return nil, nil //nolint:nilnil // PiG handler
	})
	e.OnEvent(sdk.EventSessionStart, announcer())

	visible := visibility()
	e.OnEvent(sdk.EventSessionStart, visible)
	e.OnEvent(sdk.EventModelSelect, visible)
	e.OnEvent(sdk.EventBeforeAgentStart, visible)

	return e
}

// visibility keeps the tools active while they can run: the setting is on, or the model is a Claude one whose provider
// runs them. It restores only the tools it hid, so a tool the user turned off stays off.
func visibility() sdk.EventFunc {
	var (
		mu     sync.Mutex // guards hidden
		hidden []string
	)

	return func(ctx sdk.Context, data map[string]any) (any, error) {
		provider := ctx.ModelProvider()

		if model, ok := data["model"].(map[string]any); ok {
			if p, ok := model["provider"].(string); ok && p != "" {
				provider = p
			}
		}

		active, err := ctx.GetActiveTools()
		if err != nil {
			return nil, nil //nolint:nilerr // no session yet
		}

		on := provider == claudeProvider || loadConfig(configPath()).Enabled

		mu.Lock()

		next := hideTools(active, &hidden)
		if on {
			next = showTools(active, &hidden)
		}

		mu.Unlock()

		if !slices.Equal(next, active) {
			ctx.SetActiveTools(next)
		}

		return nil, nil
	}
}

// showTools is active with the web tools it hid put back.
func showTools(active []string, hidden *[]string) []string {
	next := slices.Clone(active)
	for _, name := range *hidden {
		if !slices.Contains(next, name) {
			next = append(next, name)
		}
	}

	*hidden = nil

	return next
}

// hideTools is active without the web tools; hidden tracks the ones it took out.
func hideTools(active []string, hidden *[]string) []string {
	names := []string{SearchTool, FetchTool}
	next := make([]string, 0, len(active))

	for _, name := range active {
		if slices.Contains(names, name) {
			if !slices.Contains(*hidden, name) {
				*hidden = append(*hidden, name)
			}

			continue
		}

		next = append(next, name)
	}

	return next
}
