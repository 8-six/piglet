package crushtodo

import (
	"sync"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// app is the session's list. A handler may run while another reads it, so every access goes through [app.get] and
// [app.set].
type app struct {
	mu   sync.Mutex // guards list
	list list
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

// show publishes the list for the sidebar and draws the pill above the editor while an item is open. A list with no
// open item removes the pill.
func (a *app) show(ctx sdk.Context) {
	l := a.get()

	_ = ctx.Events().Emit(channel, l)

	if !ctx.HasUI() {
		return
	}

	if !l.open() {
		_ = ctx.SetWidget(widgetKey, nil)

		return
	}

	// Lines, not SetWidgetRenderer: renderer rows are painted at the terminal's width, which pig-crush's dock never
	// has.
	lines := []string{" " + pill(painter(ctx), l, pillWidth(ctx))}
	_ = ctx.SetWidget(widgetKey, lines, sdk.WidgetOptions{"placement": "aboveEditor"})
}

const (
	sidebarCells = 36 // the sidebar and the margins around the dock
	minPill      = 24
)

// pillWidth is the room the dock column leaves the pill.
func pillWidth(ctx sdk.Context) int {
	return max(ctx.Width()-sidebarCells, minPill)
}
