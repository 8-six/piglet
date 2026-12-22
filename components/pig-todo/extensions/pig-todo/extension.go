// Package pigtodo is the todo tool, its pill and the list published for the frontend.
package pigtodo

import (
	"sync"

	"github.com/8-six/piglin/extensions/pig-kit/cards"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// app is the session's list, accessed only through get and set.
type app struct {
	mu   sync.Mutex // guards list
	list list
	once sync.Once // subscribes to list requests once
}

// listen answers requests for the list, whichever extension starts first.
func (a *app) listen(ctx sdk.Context) {
	a.once.Do(func() {
		_, _ = ctx.Events().On(request, func(ctx sdk.Context, _ any) error {
			_ = ctx.Events().Emit(channel, a.get()) // events are best effort; without the bus the panel stays empty

			return nil
		})
	})
}

func (a *app) get() list {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.list
}

func (a *app) set(l list) {
	a.mu.Lock()
	a.list = l
	a.mu.Unlock()
}

// show publishes the list for the frontend and draws the pill above the editor while an item is open.
func (a *app) show(ctx sdk.Context) {
	l := a.get()

	_ = ctx.Events().Emit(channel, l) // events are best effort; without the bus the panel stays empty

	if !ctx.HasUI() {
		return
	}

	if !l.open() {
		_ = ctx.SetWidget(widgetKey, nil) // the widget is cosmetic

		return
	}

	// Lines, not a widget renderer, which paints at the terminal width, wider than the dock.
	lines := []string{" " + pill(painter(ctx), l, pillWidth(ctx))}
	_ = ctx.SetWidget(widgetKey, lines, sdk.WidgetOptions{"placement": "aboveEditor"}) // the widget is cosmetic
}

// onEvents registers the handlers that keep the list in step with the session.
func onEvents(e *sdk.Extension, a *app) {
	for _, event := range []string{sdk.EventSessionStart, sdk.EventSessionTree, sdk.EventSessionCompact} {
		e.OnEvent(event, func(ctx sdk.Context, _ map[string]any) (any, error) {
			a.listen(ctx)

			entries, err := ctx.SessionManager().GetBranch(nil)
			if err == nil {
				a.set(fromEntries(entries))
			}

			a.show(ctx)

			return nil, nil //nolint:nilnil // PiG's handler signature
		})
	}

	e.OnEvent(sdk.EventTurnEnd, func(ctx sdk.Context, _ map[string]any) (any, error) {
		_ = ctx.Events().Emit(channel, a.get()) // events are best effort; without the bus the panel stays empty

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("pig-todo")

	a := &app{}

	e.RegisterTool(tool(a))
	onEvents(e, a)
	e.ToolRenderer(cards.Renderer(map[string]cards.Body{toolName: todoBody}))

	return e
}

const (
	toolName  = "todo"
	widgetKey = "pig-todo"
	// channel carries the list to piglin-core, which writes it into the live file the frontend reads.
	channel = "pig:todos"
	// request asks for the list again; piglin-core sends it once it listens on channel.
	request = "pig:todos:request"
)

// Statuses of an item.
const (
	pending    = "pending"
	inProgress = "in_progress"
	completed  = "completed"
)

// Theme tokens the pill and the screen paint with.
const (
	tokenText    = "text"
	tokenMuted   = "muted"
	tokenDim     = "dim"
	tokenAccent  = "accent"
	tokenSuccess = "success"
	tokenBorder  = "border"
)
