// Package pigtodo is the pig-todo extension of truffle, the to-do list: the todo tool, the pill above the editor,
// and the list the frontend's work card and To-Do overlay show, published on an event truffle-core relays.
package pigtodo

import (
	"sync"

	"github.com/8-six/truffle/extensions/pig-kit/cards"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// app is the session's list. A handler may run while another reads it, so every access goes through [app.get] and
// [app.set].
type app struct {
	mu   sync.Mutex // guards list
	list list
	once sync.Once // subscribes to list requests once
}

// listen answers truffle-core's request for the list, which it sends once it listens: whichever extension starts
// first, the frontend gets the list restored from the session.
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

	// Lines, not SetWidgetRenderer: renderer rows are painted at the terminal's width, which truffle's dock never
	// has.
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
	// channel carries the list to truffle-core, which writes it into the live file the frontend reads.
	channel = "truffle:todos"
	// request asks for the list again; truffle-core sends it once it listens on channel.
	request = "truffle:todos:request"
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
