package piglincore

import (
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/reportscreen"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

const (
	screenWidth = reportscreen.Width
	notifyWidth = 100   // the width reports are drawn at when there is no dialog
	rpcMode     = "rpc" // no frontend draws an extension overlay in this mode
)

// overlayRows are what plain PiG shows for a screen only the frontend draws.
func overlayRows(p rowtext.Paint, title string, todos []todoItem) []string {
	if title == todoTitle {
		return todoRows(p, todos)
	}

	return []string{p.Do(rowtext.TokenMuted, "This list opens in the Piglin frontend.")}
}

// notice prints a report screen as a notice, for sessions without a UI.
func notice(ctx sdk.Context, title string, rows []string) {
	ctx.Notify(title+"\n"+strings.Join(rows, "\n"), "info")
}
