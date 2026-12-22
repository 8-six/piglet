package frontend

import (
	"strconv"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/agents"
	"github.com/8-six/truffle/frontend/livefile"
	"github.com/8-six/truffle/frontend/style"
)

// The work pages, in the order of their counts on the border.
const (
	pageAgents = "agents"
	pageJobs   = "jobs"
	pageTodos  = "todos"
)

const (
	workListRows = 8 // the rows a page's list shows before it scrolls
	promptRows   = 3 // the rows of a subagent's prompt on its details page
	fieldCells   = 9 // the label column of a details page
)

// workChip is one count on the box's bottom border and the page it opens.
type workChip struct{ page, text string }

// bgJob is a running background job: its command and when the frontend first saw it run.
type bgJob struct {
	command string
	since   time.Time
}

// workChips are the counts on the border: "2 subagents running", "1 bg job", "1/4 to-dos", or the short forms for a
// narrow box.
//
//nolint:revive // the long or the short forms
func workChips(live livefile.Live, foot fe.Footer, short bool) []workChip {
	var chips []workChip

	if short {
		if n := live.Agents.Active(); n > 0 {
			chips = append(chips, workChip{pageAgents, agents.Plural(n, "agent")})
		}
	} else if c := livefile.RunningCount(live); c != "" {
		chips = append(chips, workChip{pageAgents, c})
	}

	if n := len(bgCommands(foot)); n > 0 {
		text := agents.Plural(n, "bg job")
		if short {
			text = strconv.Itoa(n) + " bg"
		}

		chips = append(chips, workChip{pageJobs, text})
	}

	if c := livefile.TodoCount(live); c != "" {
		if short {
			c = strings.TrimSuffix(c, " to-dos") + " todos"
		}

		chips = append(chips, workChip{pageTodos, c})
	}

	return chips
}

// workChipText joins the chips: "2 subagents running · 1 bg job · 1/4 to-dos".
func workChipText(chips []workChip) string {
	parts := make([]string, len(chips))
	for i, c := range chips {
		parts[i] = c.text
	}

	return strings.Join(parts, " · ")
}

// workPages are the pages that have something to show, in the border's order.
func (s *session) workPages() []string {
	chips := workChips(s.live.view(), s.foot, false)
	pages := make([]string, len(chips))

	for i, c := range chips {
		pages[i] = c.page
	}

	return pages
}

// page is the page the card shows: the one picked, or the first with something to show when the picked one emptied.
func (s *session) page() string {
	pages := s.workPages()
	for _, p := range pages {
		if p == s.workPage {
			return p
		}
	}

	if len(pages) > 0 {
		return pages[0]
	}

	return ""
}

// boxWork paints the counts on the bottom border, each its own click target: muted while the composer
// shows, the open page's count in the accent while the card does, brighter under the pointer. The ▸ in front toggles
// the card.
func (s *session) boxWork(chips []workChip) []boxChip {
	if len(chips) == 0 {
		return nil
	}

	p := s.palette
	glyph := style.DisclosureClosed
	open := ""

	if s.workOpen {
		glyph, open = style.DisclosureOpen, s.page()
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
