// The texts of the help row's right side: the model label, the thinking level, the quota chip and the context chip,
// shortened to fit.

package frontend

import (
	"fmt"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/modelpicker"
	"github.com/8-six/pig-crush/frontend/quota"
	"github.com/8-six/pig-crush/frontend/style"
)

// Spacing of the row, in cells.
const (
	helpInfoGap      = 2 // blank cells between the hints and the model on the right
	helpMinModelName = 8 // the model name is cut down to this before the thinking level is dropped
)

// helpInfoSep separates the model, its provider and the thinking level.
const helpInfoSep = " " + style.DetailSeparator + " "

// helpQuotaSep separates the windows of the quota chip.
const helpQuotaSep = " " + style.StatusDot + " "

// helpFit shortens the model name, and drops the thinking level once the name would go under helpMinModelName, so that
// "model · thinking" fits width cells.
func helpFit(model, thinking string, width int) (fitted, level string) {
	if model == "" {
		return "", ""
	}

	if thinking != "" && width-ansi.StringWidth(helpInfoSep+thinking) < min(helpMinModelName, ansi.StringWidth(model)) {
		thinking = ""
	}

	room := width
	if thinking != "" {
		room -= ansi.StringWidth(helpInfoSep + thinking)
	}

	return ansi.Truncate(model, max(0, room), style.Ellipsis), thinking
}

// helpModelLabel is the model id without its provider path: "moonshotai/kimi-k2.7-code:floor" shows as
// "kimi-k2.7-code:floor".
func helpModelLabel(id string) string {
	return id[strings.LastIndex(id, "/")+1:]
}

// helpThinkingLabel is the level as the help row shows it: "" for a model that cannot reason, "Thinking Off" when off.
func helpThinkingLabel(level string) string {
	switch level {
	case "":
		return ""
	case "off":
		return "Thinking Off"
	default:
		return modelpicker.Capitalise(level)
	}
}

// helpQuotaWindows are the texts of the chip's windows, "5h 23%", followed by " ↻2h" when the window says when it
// resets. A zero now leaves the reset times out. It is nil for data with no usable window.
func helpQuotaWindows(q *quota.Data, now time.Time) []string {
	if !q.Usable() {
		return nil
	}

	parts := make([]string, 0, len(q.Windows))

	for _, w := range q.Windows {
		text := fmt.Sprintf("%s %d%%", w.Label, w.Percent())

		if left, ok := w.Left(now); ok && !now.IsZero() {
			text += " " + style.ResetIcon + helpResetIn(left)
		}

		parts = append(parts, text)
	}

	return parts
}

// helpResetIn is the time left in its largest unit, "now" under a minute.
func helpResetIn(left time.Duration) string {
	if short := quota.Short(left); short != "" {
		return short
	}

	return "now"
}

// helpQuotaChip is the whole chip as plain text; a zero now leaves the reset times out.
func helpQuotaChip(q *quota.Data, now time.Time) string {
	return strings.Join(helpQuotaWindows(q, now), helpQuotaSep)
}

// helpNearest is the index of the window closest to its limit, the only one the chip colours.
func helpNearest(q *quota.Data) int {
	nearest := 0

	for i := 1; i < len(q.Windows); i++ {
		if q.Windows[i].Used > q.Windows[nearest].Used {
			nearest = i
		}
	}

	return nearest
}

// helpWarnToken is the colour of a window used percent: Error from critical, Warning from warn, the chip's dim colour
// below.
func helpWarnToken(used float64, warn, critical int) style.Token {
	switch {
	case used >= float64(critical):
		return style.Error
	case used >= float64(warn):
		return style.Warning
	default:
		return style.FgMostSubtle
	}
}

// helpContextChip is the context as "ctx 45k/200k", "" while the size or the window is unknown.
func helpContextChip(u fe.ContextUsage) string {
	if u.Unknown || u.ContextWindow <= 0 {
		return ""
	}

	return "ctx " + style.Compact(u.Tokens) + "/" + style.Compact(u.ContextWindow)
}
