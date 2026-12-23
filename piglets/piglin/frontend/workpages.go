package frontend

import (
	"slices"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"

	"github.com/8-six/piglin/frontend/jobs"
	"github.com/8-six/piglin/frontend/livefile"
	"github.com/8-six/piglin/frontend/style"
)

// The work pages, in the order of their counts on the border.
const (
	pageAgents = "agents"
	pageJobs   = "jobs"
	pageTodos  = "todos"
)

const (
	workListRows = 8 // the rows a page's list shows before it scrolls
	fieldCells   = 9 // the label column of a details page
)

// workChip is one count on the box's bottom border and the page it opens.
type workChip struct{ page, text string }

// chipForm is how much of their words the counts keep.
type chipForm int

const (
	chipsWhole chipForm = iota
	chipsShort
	chipsLeast
)

// workChips are the counts on the border.
func workChips(live livefile.Live, form chipForm) []workChip {
	short := form != chipsWhole

	var chips []workChip

	if short {
		if n := live.Agents.Active(); n > 0 {
			chips = append(chips, workChip{pageAgents, icon.Agent.Lead() + rowtext.Plural(n, "agent")})
		}
	} else if c := livefile.RunningCount(live); c != "" {
		chips = append(chips, workChip{pageAgents, icon.Agent.Lead() + c})
	}

	if n := jobs.Running(live.Jobs); n > 0 {
		chips = append(chips, workChip{pageJobs, icon.Shell.Lead() + rowtext.Plural(n, "job")})
	}

	if c := livefile.TodoCount(live); c != "" {
		if form == chipsLeast {
			c = strings.TrimSuffix(c, " to-dos")
		}

		chips = append(chips, workChip{pageTodos, icon.Todo.Lead() + c})
	}

	return chips
}

// workChipText joins the chips: "2 subagents running · 1 job · 1/4 to-dos".
func workChipText(chips []workChip) string {
	parts := make([]string, len(chips))
	for i, c := range chips {
		parts[i] = c.text
	}

	return strings.Join(parts, " · ")
}

// workPages are the pages that have something to show, in the border's order: what ended keeps its page.
func (s *session) workPages() []string {
	live := s.live.view()

	var pages []string

	if live.Agents != nil && len(live.Agents.Runs) > 0 {
		pages = append(pages, pageAgents)
	}

	if len(live.Jobs) > 0 {
		pages = append(pages, pageJobs)
	}

	if len(live.Tasks) > 0 {
		pages = append(pages, pageTodos)
	}

	return pages
}

// page is the page the card shows: the one picked, else the first that the border counts, else the first there is.
func (s *session) page() string {
	pages := s.workPages()
	if slices.Contains(pages, s.workPage) {
		return s.workPage
	}

	if chips := workChips(s.live.view(), chipsWhole); len(chips) > 0 {
		return chips[0].page
	}

	if len(pages) > 0 {
		return pages[0]
	}

	return ""
}

// boxWork draws the counts, each clickable.
func (s *session) boxWork(chips []workChip) []boxChip {
	if len(chips) == 0 {
		return nil
	}

	p := s.palette
	glyph := icon.Closed.String()
	open := ""

	if s.workOpen {
		glyph, open = icon.Open.String(), s.page()
	}

	toggle := hotID(kindWork, workTarget)
	out := []boxChip{{id: toggle, text: s.hot.Paint(p, toggle, style.TextMuted, glyph), gap: boxChipSep}}

	gap := " "

	for i, c := range chips {
		if i > 0 {
			gap = boxChipSep
		}

		id := hotID(kindWork, c.page)
		text := s.hot.Paint(p, id, style.TextMuted, c.text)

		if c.page == open {
			text = style.Strong(s.hot.Paint(p, id, style.Accent, c.text))
		}

		out = append(out, boxChip{id: id, text: text, gap: gap})
	}

	return out
}
