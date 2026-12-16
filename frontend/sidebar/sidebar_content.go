package sidebar

import (
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/style"
)

// Input is everything the sidebar draws from.
type Input struct {
	Footer  fe.Footer
	Live    Live
	Version string
	Now     time.Time
	// HoverSkill is the name of the skill under the pointer, "" for none.
	HoverSkill string
	// HoverQuota is set while the pointer is over the plan usage rows.
	HoverQuota bool
	// HoverCheckpoints is set while the pointer is over the checkpoint rows.
	HoverCheckpoints bool
	// HoverAgents is set while the pointer is over the agents rows.
	HoverAgents bool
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
	// Focused keeps the scrollbar visible while the sidebar has keyboard focus.
	Focused bool
}

// Titles of the sections that fold.
const (
	titlePlan        = "Plan usage"
	titleCheckpoints = "Checkpoints"
	titleAgents      = "Agents"
	titleTodo        = "To-do"
	titleLSPs        = "LSPs"
	titleMCPs        = "MCPs"
	titleSkills      = "Skills"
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
	planTop  int            // line of the first plan usage row, 0 when the block is absent
	cpTop    int            // line of the first checkpoint row, 0 when the section is absent
	cpRows   int            // checkpoint rows drawn
	agTop    int            // line of the first agents row, 0 when the section is absent
	agRows   int            // agents rows drawn
}

// build draws the content in p; lit is the palette of what the pointer is over.
func build(p, lit style.Palette, in Input, width int) built {
	var out built

	out.lines = append(out.lines, pathLines(p, in.Footer, in.Live.Git, width)...)
	out.lines = append(out.lines, "")

	foot, stats := in.Live.Streaming.Apply(in.Footer, in.Live.Stats)

	rows, spots := usageRows(p, foot, stats, in.Now, width, usageOptions{
		card: in.Card, guess: in.Live.Streaming.Guessed(), open: in.UsageOpen, hover: in.HoverSection,
		prune: in.Live.Prune,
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

	out.reportSections(p, in, width, add)

	if len(in.Live.Tasks) > 0 {
		add(titleTodo, TodoRows(p, in.Live.Tasks, width), false)
	}

	for len(out.lines) > 0 && out.lines[len(out.lines)-1] == "" {
		out.lines = out.lines[:len(out.lines)-1]
	}

	return out
}
