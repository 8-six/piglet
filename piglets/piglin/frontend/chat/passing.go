package chat

import (
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

// passing starts the notices of the piglin extensions that only confirm a key or a command.
var passing = []string{ //nolint:gochecknoglobals // a fixed list
	"Mode: ", "Background job ", "Moved to the background: ", "No background jobs", "No foreground bash command",
	"No subagent is running", "Unknown command /",
}

// Passing reports whether a notice is worth a moment on the box's border and no place in the chat.
func Passing(n fe.Toast) bool {
	return n.Source != HostSource &&
		slices.ContainsFunc(passing, func(start string) bool { return strings.HasPrefix(n.Text, start) })
}
