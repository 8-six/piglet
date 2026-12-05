package sidebar

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
	newSession  = "New Session"
	titleRows   = 2
	warnPercent = 80 // Crush flags context use above this
	hotPercent  = 90
)

// Input is everything the sidebar draws from.
type Input struct {
	Footer  fe.Footer
	Live    Live
	Version string
	Now     time.Time
	// HoverSkill is the name of the skill under the pointer, "" for none.
	HoverSkill string
	// HoverSection is the title of the section header under the pointer, "" for none.
	HoverSection string
	// Collapsed holds the titles of the sections folded to their header.
	Collapsed map[string]bool
}

// content builds the scrolling part of the sidebar, width cells wide, in Crush's order and without a modified files
// section.
func content(p style.Palette, in Input, width int) []string {
	lines, _ := build(p, in, width)

	return lines
}

// build is content that also reports the line of each section header, by title.
func build(p style.Palette, in Input, width int) (lines []string, heads map[string]int) {
	lines = titleLines(p, in.Footer.SessionName, width)
	lines = append(lines, "")
	lines = append(lines, pathLines(p, in.Footer, in.Live.Git, width)...)
	lines = append(lines, "")
	lines = append(lines, modelLines(p, in.Footer, width)...)
	lines = append(lines, "")
	heads = map[string]int{}

	add := func(title string, rows []string, blankAfter bool) {
		heads[title] = len(lines)
		lines = append(lines, section(p, title, width, rows, sectionState{
			collapsed: in.Collapsed[title], hover: in.HoverSection == title,
		})...)

		if blankAfter {
			lines = append(lines, "")
		}
	}

	if len(in.Live.Tasks) > 0 {
		add("To-do", todoRows(p, in.Live.Tasks, width), true)
	}

	if in.Live.Usage != nil {
		add("Plan usage", usageRows(p, *in.Live.Usage, in.Now, width), true)
	}

	add("LSPs", lspRows(p, in.Live.LSPs, width), true)
	add("MCPs", mcpRows(p, in.Live.MCPs, width), true)
	add("Skills", skillRows(p, in.Live.Skills, in.HoverSkill, width), false)

	return lines, heads
}

func titleLines(p style.Palette, name string, width int) []string {
	if name == "" {
		name = newSession
	}

	wrapped := strings.Split(ansi.Wrap(name, width, ""), "\n")
	if len(wrapped) > titleRows {
		wrapped = wrapped[:titleRows]
		wrapped[titleRows-1] = ansi.Truncate(wrapped[titleRows-1]+" ", width-1, "") + style.Ellipsis
	}

	for i, line := range wrapped {
		wrapped[i] = p.Fg(style.FgBase, line)
	}

	return wrapped
}

// pathLines puts the branch and its git status above the working directory, which is shortened fish-style when it does
// not fit.
func pathLines(p style.Palette, f fe.Footer, git *Git, width int) []string {
	var lines []string

	if f.GitBranch != "" {
		branch := p.Fg(style.FgMoreSubtle, f.GitBranch)
		if marks := gitMarks(p, git); marks != "" {
			branch += " " + marks
		}

		lines = append(lines, ansi.Truncate(branch, width, style.Ellipsis))
	}

	return append(lines, p.Fg(style.FgMoreSubtle, ShortenPath(f.Cwd, homeDir(), width)))
}

func modelLines(p style.Palette, f fe.Footer, width int) []string {
	icon := p.Fg(style.Secondary, style.ModelIcon)
	name := p.Fg(style.FgBase, ansi.Truncate(f.Model, max(0, width-ansi.StringWidth(icon)-1), style.Ellipsis))
	first := icon + " " + name
	lines := []string{first}

	if f.Provider != "" {
		via := p.Fg(style.FgMoreSubtle, "via "+f.Provider)
		if ansi.StringWidth(first)+1+ansi.StringWidth(via) <= width {
			lines[0] = first + " " + via
		} else {
			lines = append(lines, via)
		}
	}

	if f.ThinkingLevel != "" {
		lines = append(lines, p.Fg(style.FgMoreSubtle, "Reasoning "+effort(f.ThinkingLevel)))
	}

	return append(lines, "  "+contextLine(p, f))
}

// effort capitalises a thinking level the way Crush does.
func effort(level string) string {
	if level == "xhigh" {
		return "X-High"
	}

	runes := []rune(level)
	if len(runes) > 0 {
		runes[0] = unicode.ToUpper(runes[0])
	}

	return string(runes)
}

func contextLine(p style.Palette, f fe.Footer) string {
	usage := f.ContextUsage
	percent := fmt.Sprintf("%d%%", int(usage.Percent))
	text := p.Fg(style.FgSubtle, percent) + " " + p.Fg(style.FgMoreSubtle, "("+tokens(usage.Tokens)+")")

	if usage.Percent > warnPercent {
		text = p.Fg(style.Warning, style.WarningIcon) + " " + text
	}

	return text + " " + p.Fg(style.FgMoreSubtle, fmt.Sprintf("$%.2f", f.UsageTotals.Cost))
}

func usageRows(p style.Palette, u Usage, now time.Time, width int) []string {
	rows := make([]string, 0, len(u.Limits))

	for _, limit := range u.Limits {
		percent := fmt.Sprintf("%d%%", int(math.Round(limit.Utilization)))
		desc := percent

		if left := until(limit.ResetsAt, now); left != "" {
			desc += " · " + left
		}

		icon := p.Fg(usageToken(limit.Utilization), style.ToolPending)
		rows = append(rows, row{icon: icon, title: limit.Label, desc: desc}.render(p, width))
	}

	return rows
}

// usageToken is the colour of a limit's dot: calm until it nears the limit.
func usageToken(percent float64) style.Token {
	switch {
	case percent >= hotPercent:
		return style.Error
	case percent >= warnPercent:
		return style.Warning
	default:
		return style.Success
	}
}

func lspRows(p style.Palette, lsps []LSP, width int) []string {
	rows := make([]string, 0, len(lsps))

	for _, lsp := range lsps {
		r := row{title: lsp.Name}

		switch lsp.State {
		case "ready":
			r.icon = p.Fg(style.Success, style.ToolPending)
			r.extra = diagnostics(p, lsp)
		case "starting":
			r.icon, r.desc = p.Fg(style.Warning, style.ToolPending), "starting..."
		case "error":
			r.icon, r.desc = p.Fg(style.Error, style.ToolPending), "error"
			if lsp.Error != "" {
				r.desc += ": " + lsp.Error
			}
		default:
			r.icon, r.desc = p.Fg(style.FgMostSubtle, style.ToolPending), "idle"
		}

		rows = append(rows, r.render(p, width))
	}

	return rows
}

func diagnostics(p style.Palette, lsp LSP) string {
	var parts []string

	if lsp.Errors > 0 {
		parts = append(parts, p.Fg(style.Error, fmt.Sprintf("E%d", lsp.Errors)))
	}

	if lsp.Warnings > 0 {
		parts = append(parts, p.Fg(style.Warning, fmt.Sprintf("W%d", lsp.Warnings)))
	}

	return strings.Join(parts, " ")
}

func mcpRows(p style.Palette, mcps []MCP, width int) []string {
	rows := make([]string, 0, len(mcps))

	for _, mcp := range mcps {
		desc := fmt.Sprintf("%d tools", mcp.Tools)
		if mcp.Tools == 1 {
			desc = "1 tool"
		}

		rows = append(rows, row{icon: p.Fg(style.Success, style.ToolPending), title: mcp.Name, desc: desc}.render(p, width))
	}

	return rows
}

func skillRows(p style.Palette, skills []Skill, hover string, width int) []string {
	rows := make([]string, 0, len(skills))

	for _, skill := range skills {
		rows = append(rows, row{
			icon: p.Fg(style.Success, style.SkillIcon), title: skill.Name, hot: hover != "" && skill.Name == hover,
		}.render(p, width))
	}

	return rows
}

// todoRows draws the list with Crush's glyphs: a green check, an arrow for the item in progress, a bullet otherwise.
func todoRows(p style.Palette, tasks []Task, width int) []string {
	rows := make([]string, 0, len(tasks))

	for _, task := range tasks {
		r := row{icon: p.Fg(style.FgMoreSubtle, style.TodoPending), title: task.Content}

		switch task.Status {
		case "completed":
			r.icon = p.Fg(style.Success, style.TodoDone)
		case "in_progress":
			r.icon = p.Fg(style.Primary, style.TodoInProgress)

			if task.ActiveForm != "" {
				r.title = task.ActiveForm
			}
		default:
		}

		rows = append(rows, r.render(p, width))
	}

	return rows
}

// gitMarks is the status after the branch, starship-like: the operation in progress, then the counts that are not
// zero as ⇣ behind, ⇡ ahead, * stashes, ~ conflicts, + staged, ! unstaged and ? untracked.
func gitMarks(p style.Palette, g *Git) string {
	if g == nil {
		return ""
	}

	var parts []string

	if g.State != "" {
		parts = append(parts, p.Fg(style.Warning, g.State))
	}

	counts := []struct {
		glyph string
		n     int
		token style.Token
	}{
		{"⇣", g.Behind, style.Info},
		{"⇡", g.Ahead, style.Info},
		{"*", g.Stashes, style.FgSubtle},
		{"~", g.Conflicts, style.Error},
		{"+", g.Staged, style.Success},
		{"!", g.Unstaged, style.Warning},
		{"?", g.Untracked, style.FgSubtle},
	}

	for _, c := range counts {
		if c.n > 0 {
			parts = append(parts, p.Fg(c.token, c.glyph+strconv.Itoa(c.n)))
		}
	}

	return strings.Join(parts, " ")
}
