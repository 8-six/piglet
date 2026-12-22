package piglincore

import (
	"github.com/8-six/piglin/extensions/pig-kit/reportscreen"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
)

const (
	screenWidth = reportscreen.Width
	rpcMode     = "rpc" // no frontend draws an extension overlay in this mode
)

// overlayRows are what plain PiG shows for a screen only the frontend draws.
func overlayRows(p rowtext.Paint, title string, todos []todoItem) []string {
	if title == todoTitle {
		return todoRows(p, todos)
	}

	return []string{p.Do(rowtext.TokenMuted, "This list opens in the Piglin frontend.")}
}
