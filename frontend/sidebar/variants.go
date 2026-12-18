package sidebar

// Prototype helpers for the layouts without a sidebar (TRUFFLE_LAYOUT). Not part of the shipped frontend.

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/agents"
	"github.com/8-six/truffle/frontend/format"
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
	f, _ = live.Streaming.Apply(f, nil)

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

// Chip is one short labelled figure.
type Chip struct{ Label, Value string }

// Figures are the session figures the sidebar's usage block showed: cost, speed, cache and pruning.
func Figures(f fe.Footer, live Live) []Chip {
	f, stats := live.Streaming.Apply(f, live.Stats)
	out := []Chip{{"", fmt.Sprintf("$%.2f", f.UsageTotals.Cost)}}

	if stats != nil {
		if n := len(stats.Speeds); n > 0 {
			out = append(out, Chip{"", format.Speed(stats.Speeds[n-1])})
		}

		if total := stats.CacheRead + stats.NewInput; total > 0 {
			out = append(out, Chip{"cache", format.Percent(float64(stats.CacheRead) * percentOf / float64(total))})
		}
	}

	return out
}

// Services are the counts of language servers, MCP servers and skills, with LSP errors in the error colour.
func Services(p style.Palette, live Live) []string {
	var out []string //nolint:prealloc // a few rows, appended in turn

	lsp := strconv.Itoa(len(live.LSPs)) + " LSP"
	if errs := lspErrors(live.LSPs); errs > 0 {
		lsp += " " + p.Fg(style.Error, fmt.Sprintf("%s %d", style.ErrorIcon, errs))
	}

	out = append(out, lsp, strconv.Itoa(len(live.MCPs))+" MCP", agents.Plural(len(live.Skills), "skill"))

	return out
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

// Activity is what is going on right now: the live subagent runs, then the to-dos, at most rows lines, the newest
// subagents and the to-dos around the one in progress first.
//
//nolint:gocognit // one branch per case it draws
func Activity(p style.Palette, live Live, now time.Time, width, rows int) []string {
	var out []string

	if live.Agents != nil {
		for _, r := range live.Agents.Runs {
			if !r.Live() {
				continue
			}

			spec := style.Status(r.Status)
			desc := format.Duration(r.Elapsed(now))

			if tokens := agents.Tokens(r.Tokens); tokens != "" {
				desc = tokens + " " + style.DetailSeparator + " " + desc
			}

			title := p.Fg(style.Primary, r.Mode) + " " + r.Description
			if r.Background {
				title += p.Fg(style.FgMoreSubtle, " (bg)")
			}

			out = append(out, row{icon: p.Fg(spec.Token, spec.Glyph), title: title, desc: desc}.render(p, width))
		}
	}

	todos := TodoRows(p, live.Tasks, width)
	if room := rows - len(out); room > 0 && len(todos) > room {
		start := 0

		for i, t := range live.Tasks {
			if t.Status == "in_progress" {
				start = max(0, min(i-1, len(todos)-room))

				break
			}
		}

		todos = todos[start : start+room]
	}

	out = append(out, todos...)

	if len(out) > rows {
		out = out[:rows]
	}

	return out
}

// Pad right-aligns right after left in width cells, cutting left first.
func Pad(left, right string, width int) string {
	rw := ansi.StringWidth(right)
	left = ansi.Truncate(left, max(0, width-rw-1), style.Ellipsis)

	return left + strings.Repeat(" ", max(1, width-ansi.StringWidth(left)-rw)) + right
}
