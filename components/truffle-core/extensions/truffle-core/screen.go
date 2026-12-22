package trufflecore

import (
	"strings"

	"github.com/8-six/truffle/extensions/pig-kit/reportscreen"
	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

const (
	screenWidth = reportscreen.Width
	notifyWidth = 100   // the width reports are drawn at when there is no dialog
	rpcMode     = "rpc" // no frontend draws an extension overlay in this mode
)

// overlayRows are the rows plain PiG shows for a screen the frontend draws as a list: the to-dos, else a hint, since
// the list itself lives in the frontend.
func overlayRows(p rowtext.Paint, title string, todos []todoItem) []string {
	if title == todoTitle {
		return todoRows(p, todos)
	}

	return []string{p.Do(rowtext.TokenMuted, "This list opens in the Truffle frontend.")}
}

// notice prints a report screen as a notice, for sessions without a UI.
func notice(ctx sdk.Context, title string, rows []string) {
	ctx.Notify(title+"\n"+strings.Join(rows, "\n"), "info")
}
