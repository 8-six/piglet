package sidebar

import (
	"slices"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
	padding       = 2 // the content is the sidebar's width less this, leaving the scrollbar column and a gap
	scrollbarHold = 1500 * time.Millisecond
)

// Sidebar holds the scroll state; the zero value is ready.
type Sidebar struct {
	offset      int
	shownUntil  time.Time
	total, view int // measured by the last Render, so Scroll can clamp

	// Measured by the last Render, so SkillAt can map a pane row to a skill.
	head, skillTop int
	width          int // of the pane, scrollbar column included
	skills         []Skill
	heads          map[string]int // line of each section header in the content

	collapsed map[string]bool // titles of the sections folded to their header
	open      map[string]bool // SPEED and CACHE titles unfolded to their details
	spots     []spot          // the SPEED and CACHE headers, in content lines
}

// Collapsed is the titles of the folded sections, for Input.
func (s *Sidebar) Collapsed() map[string]bool { return s.collapsed }

// Toggle folds a section to its header, or unfolds it; for SPEED and CACHE it shows or hides their details.
func (s *Sidebar) Toggle(title string) {
	if title == TitleContext {
		return
	}

	if title == titleSpeed || title == titleCache {
		if s.open == nil {
			s.open = map[string]bool{}
		}

		s.open[title] = !s.open[title]

		return
	}

	if s.collapsed == nil {
		s.collapsed = map[string]bool{}
	}

	if s.collapsed[title] {
		delete(s.collapsed, title)
	} else {
		s.collapsed[title] = true
	}
}

// SectionAt is the title of the section, or the SPEED or CACHE block, whose header is drawn on a cell of the sidebar
// pane (col counted from its left), as of the last Render.
func (s *Sidebar) SectionAt(row, col int) (string, bool) {
	if row < s.head || row >= s.head+s.view {
		return "", false
	}

	line := row - s.head + s.offset

	for _, sp := range s.spots {
		if sp.line == line && col >= sp.from && col < sp.to {
			return sp.name, true
		}
	}

	for title, at := range s.heads {
		if at == line {
			return title, true
		}
	}

	return "", false
}

// SkillAt is the skill drawn on a row of the sidebar pane, counted from its top, as of the last Render.
func (s *Sidebar) SkillAt(row int) (Skill, bool) {
	if row < s.head || row >= s.head+s.view || len(s.skills) == 0 {
		return Skill{}, false
	}

	index := row - s.head + s.offset - s.skillTop
	if index < 0 || index >= len(s.skills) {
		return Skill{}, false
	}

	return s.skills[index], true
}

// Hit is a clickable run of the sidebar as of the last Render: a section header, or a skill row when Skill is set. Row
// and the cells [From, To) are counted from the pane's top left.
type Hit struct {
	Section, Skill string
	Row            int
	From, To       int
}

// Hits are the clickable runs on the visible rows, top to bottom: skill rows, section headers and the SPEED and CACHE
// headers.
func (s *Sidebar) Hits() []Hit {
	var hits []Hit

	for row := s.head; row < s.head+s.view; row++ {
		if skill, ok := s.SkillAt(row); ok {
			hits = append(hits, Hit{Skill: skill.Name, Row: row, To: s.width})

			continue
		}

		line := row - s.head + s.offset

		for _, sp := range s.spots {
			if sp.line == line {
				hits = append(hits, Hit{Section: sp.name, Row: row, From: sp.from, To: min(sp.to, s.width)})
			}
		}

		for title, at := range s.heads {
			if at == line && !slices.ContainsFunc(hits, func(h Hit) bool { return h.Row == row && h.Section != "" }) {
				hits = append(hits, Hit{Section: title, Row: row, To: s.width})
			}
		}
	}

	return hits
}

// SkillNamed is the skill with that name, as of the last Render.
func (s *Sidebar) SkillNamed(name string) (Skill, bool) {
	for _, skill := range s.skills {
		if skill.Name == name {
			return skill, true
		}
	}

	return Skill{}, false
}

// Scroll moves the content by delta rows and shows the scrollbar for a moment.
func (s *Sidebar) Scroll(delta int, now time.Time) {
	s.offset = clamp(s.offset+delta, s.total, s.view)
	s.shownUntil = now.Add(scrollbarHold)
}

// Animating reports whether a repaint at now may change the scrollbar: it lasts until a second after the bar hides, so
// a poll never misses the repaint that removes it.
func (s *Sidebar) Animating(now time.Time) bool { return now.Before(s.shownUntil.Add(time.Second)) }

// Render draws the sidebar in width x height cells: the fixed logo, then the scrolling content with its scrollbar in
// the last column.
func (s *Sidebar) Render(p style.Palette, in Input, width, height int) []string {
	if width <= 0 || height <= 0 {
		return nil
	}

	inner := max(width-padding, 1)
	in.Collapsed, in.UsageOpen = s.collapsed, s.open

	lit := p
	if in.Dim {
		p = p.Recede()
	}

	lines := logoLines(p, inner, height, in.Version)
	lines = lines[:min(len(lines), height)]

	laid := build(p, lit, in, inner)
	body, heads := laid.lines, laid.heads
	view := height - len(lines)

	s.total, s.view, s.width = len(body), view, width
	s.head, s.skills, s.skillTop, s.heads, s.spots = len(lines), in.Live.Skills, laid.skillTop, heads, laid.spots

	if s.collapsed["Skills"] {
		s.skills = nil
	}

	s.offset = clamp(s.offset, s.total, s.view)

	start, end := s.offset, min(s.offset+view, len(body))
	visible := body[min(start, end):end]

	bar := style.Scrollbar{Total: len(body), View: view, Offset: s.offset}.Cells(p, in.Now.Before(s.shownUntil))

	for i, line := range visible {
		line = ansi.Truncate(line, inner, "")

		if bar != nil {
			line = style.Scrollbar{}.Append(line, width-1, bar[i])
		}

		lines = append(lines, line)
	}

	return lines
}

func clamp(offset, total, view int) int {
	return min(max(offset, 0), max(0, total-view))
}
