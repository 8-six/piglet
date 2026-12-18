package livefile

// What the box and the work card show from the live file: the folder and branch, the context meter, the mode and the
// counts of running work.

import (
	"fmt"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/agents"
	"github.com/8-six/truffle/frontend/style"
	"github.com/8-six/truffle/frontend/truncate"
)

// Where is "branch marks  ~/path", fitted to width.
func Where(p style.Palette, f fe.Footer, live Live, width int) string {
	branch := ""
	if f.GitBranch != "" {
		branch = p.Fg(style.TextMuted, f.GitBranch)
		if marks := gitMarks(p, live.Git); marks != "" {
			branch += " " + marks
		}

		branch += "  "
	}

	room := max(0, width-ansi.StringWidth(branch))

	return ansi.Truncate(branch+p.Fg(style.TextMuted, shortCwd(f.Cwd, homeDir(), room)), width, style.Ellipsis)
}

// shortCwd is the folder in width cells: "~" for the home folder, then, while it is too wide, the folders before the
// last two cut to their first letter as fish does ("~/c/piglet/frontend"), and only then cut from the left.
func shortCwd(path, home string, width int) string {
	if home != "" && home != "/" && (path == home || strings.HasPrefix(path, home+"/")) {
		path = "~" + strings.TrimPrefix(path, home)
	}

	parts := strings.Split(path, "/")

	for i := 0; i < len(parts)-2 && ansi.StringWidth(strings.Join(parts, "/")) > width; i++ {
		if r := []rune(parts[i]); len(r) > 1 && parts[i] != "~" {
			parts[i] = string(r[0])
		}
	}

	return truncate.Path(strings.Join(parts, "/"), width)
}

// Meter is "ctx ━━━━──── 12% 15k/128k" with a bar barCells wide; "" while the size is unknown.
//
//nolint:revive // with or without its label
func Meter(p style.Palette, f fe.Footer, live Live, barCells int, label bool) string {
	f = live.Streaming.Apply(f)

	u := f.ContextUsage
	if u.Unknown || u.ContextWindow <= 0 {
		return ""
	}

	percent, figures, fill := contextFigures(u, live.Streaming.Guessed())
	text := ""

	if label {
		text = p.Fg(style.TextMuted, "ctx") + " "
	}

	if barCells > 0 {
		text += bar(p, fill, barCells) + " "
	}

	return text + p.Fg(style.LimitToken(fill), percent) + " " + p.Fg(style.FgMoreSubtle, figures)
}

// Mode is the active primary mode, "default" without a report.
func Mode(live Live) string {
	if live.Agents == nil || live.Agents.Mode == "" {
		return "default"
	}

	return live.Agents.Mode
}

// TodoCount is "2/5 to-dos" (done of all), "" without a list.
func TodoCount(live Live) string {
	if len(live.Tasks) == 0 {
		return ""
	}

	done := 0

	for _, t := range live.Tasks {
		if t.Status == "completed" || t.Status == "done" {
			done++
		}
	}

	return fmt.Sprintf("%d/%d to-dos", done, len(live.Tasks))
}

// RunningCount is "2 subagents running", "" with none.
func RunningCount(live Live) string {
	n := live.Agents.Active()
	if n == 0 {
		return ""
	}

	return agents.Plural(n, "subagent") + " running"
}

// Pad right-aligns right after left in width cells, cutting left first.
func Pad(left, right string, width int) string {
	rw := ansi.StringWidth(right)
	left = ansi.Truncate(left, max(0, width-rw-1), style.Ellipsis)

	return left + strings.Repeat(" ", max(1, width-ansi.StringWidth(left)-rw)) + right
}
