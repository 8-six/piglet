package corestate

// What the box and work card show from the live state.

import (
	"fmt"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
	"github.com/8-six/piglin/frontend/truncate"
)

// Where is "~/path  branch marks", fitted to width.
func Where(p style.Palette, f fe.Footer, live Live, width int) string {
	const gap = "  "

	branch := ""
	if f.GitBranch != "" {
		branch = p.Fg(style.TextMuted, icon.Branch.Lead()+f.GitBranch)
		if marks := gitMarks(p, live.Git); marks != "" {
			branch += " " + marks
		}

		if f.Cwd != "" {
			branch = ansi.Truncate(branch, width/2, style.Ellipsis) //nolint:mnd // reserve at least half for the path
		}
	}

	room := max(0, width-ansi.StringWidth(branch))
	if branch != "" && f.Cwd != "" {
		room = max(0, room-ansi.StringWidth(gap))
	}

	folder := icon.Folder.Lead()

	path := shortCwd(f.Cwd, homeDir(), max(0, room-ansi.StringWidth(folder)))
	if path != "" {
		path = p.Fg(style.TextMuted, folder+path)
	}

	if path != "" && branch != "" {
		path += gap
	}

	return ansi.Truncate(path+branch, width, style.Ellipsis)
}

// shortCwd shortens the folder as fish does, then cuts from the left.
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

// Meter is "ctx ━━━━──── 12% 15k/128k", "" when unknown.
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

// DefaultMode is the session's own configuration without an active primary mode.
const DefaultMode = "default"

// Mode is the active primary mode, [DefaultMode] without a report.
func Mode(live Live) string {
	if live.Agents == nil || live.Agents.Mode == "" {
		return DefaultMode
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

	return rowtext.Plural(n, "subagent") + " running"
}

// Pad right-aligns right after left in width cells, cutting left first.
func Pad(left, right string, width int) string {
	rw := ansi.StringWidth(right)
	left = ansi.Truncate(left, max(0, width-rw-1), style.Ellipsis)

	return left + strings.Repeat(" ", max(1, width-ansi.StringWidth(left)-rw)) + right
}
