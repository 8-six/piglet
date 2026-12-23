package chat

import (
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

// passing starts the notices, of PiG and of the piglin extensions, that only confirm a key or a command.
var passing = []string{ //nolint:gochecknoglobals // a fixed list
	"Copied ", "Session name set: ", "Restored ", "No queued messages to restore", "Queued message for after compaction",
	"Thinking blocks: ", "Tool output: ", "Nothing to prune", "Pruning ", "Stopping ", "Reloaded ",
	"Mode: ", "Model: ", "Moved to the background: ", "No background jobs", "No foreground bash command",
	"No subagent is running", "Unknown command /",
}

// Passing reports whether a notice is worth a moment on the box's border and no place in the chat.
func Passing(n fe.Toast) bool {
	return n.Level != fe.ToastError &&
		slices.ContainsFunc(passing, func(start string) bool { return strings.HasPrefix(n.Text, start) })
}
