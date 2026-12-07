package prune

import (
	"fmt"
	"strconv"

	"github.com/8-six/pig-crush/frontend/style"
)

// Brief is the sidebar's one line: "pruning off", "pruning paused", or the saved tokens and the pending ones.
func (d Data) Brief() string {
	switch {
	case d.Paused:
		return "Prune paused"
	case !d.Enabled:
		return "Prune off"
	}

	line := "Prune saved " + compact(d.Applied.LastRequest)
	if d.Pending.Tokens > 0 {
		line += " " + style.DetailSeparator + " " + compact(d.Pending.Tokens) + " pending"
	}

	return line
}

func compact(tokens int) string {
	if tokens >= 1000 { //nolint:mnd // thousands
		return fmt.Sprintf("%.1fk", float64(tokens)/1000) //nolint:mnd // as above
	}

	return strconv.Itoa(tokens)
}
