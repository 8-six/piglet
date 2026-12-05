package sidebar

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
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
	// UsageOpen holds the titles of the SPEED and CACHE blocks unfolded to their details.
	UsageOpen map[string]bool
	// Card draws the usage block as a card, always open.
	Card bool
	// Dim paints the sidebar close to the background.
	Dim bool
}

// Titles of the sections that fold.
const (
	titlePlan   = "Plan usage"
	titleTodo   = "To-do"
	titleLSPs   = "LSPs"
	titleMCPs   = "MCPs"
	titleSkills = "Skills"
)

// content builds the scrolling part of the sidebar, width cells wide: the path, the model and usage block, then LSPs,
// MCPs, skills, plan usage and, last, the to-do list.
func content(p style.Palette, in Input, width int) []string {
	return build(p, p, in, width).lines
}

// built is the content with where its clickable parts sit.
type built struct {
	lines    []string
	heads    map[string]int // line of each section header, by title
	spots    []spot         // SPEED and CACHE headers, in content lines
	skillTop int            // line of the first skill row
}

// build draws the content in p; lit is the palette of what the pointer is over.
func build(p, lit style.Palette, in Input, width int) built {
	var out built

	out.lines = append(out.lines, pathLines(p, in.Footer, in.Live.Git, width)...)
	out.lines = append(out.lines, "")

	rows, spots := usageRows(p, in.Footer, in.Live.Stats, in.Now, width, usageOptions{
		card: in.Card, open: in.UsageOpen, hover: in.HoverSection,
	})

	for _, sp := range spots {
		sp.line += len(out.lines)
		out.spots = append(out.spots, sp)
	}

	out.lines = append(out.lines, rows...)
	out.lines = append(out.lines, "")
	out.heads = map[string]int{}

	add := func(title string, rows []string, blankAfter bool) {
		out.heads[title] = len(out.lines)
		out.lines = append(out.lines, section(p, lit, title, width, rows, sectionState{
			collapsed: in.Collapsed[title], hover: in.HoverSection == title,
		})...)

		if blankAfter {
			out.lines = append(out.lines, "")
		}
	}

	add(titleLSPs, lspRows(p, in.Live.LSPs, width), true)
	add(titleMCPs, mcpRows(p, in.Live.MCPs, width), true)

	out.skillTop = len(out.lines) + 2 //nolint:mnd // the header and a blank row

	add(titleSkills, skillRows(p, lit, in.Live.Skills, in.HoverSkill, width), true)

	if in.Live.Usage != nil {
		add(titlePlan, planRows(p, *in.Live.Usage, in.Now, width), true)
	}

	if len(in.Live.Tasks) > 0 {
		add(titleTodo, todoRows(p, in.Live.Tasks, width), false)
	}

	for len(out.lines) > 0 && out.lines[len(out.lines)-1] == "" {
		out.lines = out.lines[:len(out.lines)-1]
	}

	return out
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

func planRows(p style.Palette, u Usage, now time.Time, width int) []string {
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

func skillRows(p, lit style.Palette, skills []Skill, hover string, width int) []string {
	rows := make([]string, 0, len(skills))

	for _, skill := range skills {
		hot := hover != "" && skill.Name == hover
		pal := p

		if hot {
			pal = lit
		}

		rows = append(rows, row{
			icon: pal.Fg(style.Success, style.SkillIcon), title: skill.Name, hot: hot,
		}.render(pal, width))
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
