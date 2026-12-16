// Package sidebar draws Crush's sidebar: logo, session title, working directory, model info and resource sections.
package sidebar

import (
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
	planTop        int            // line of the first plan usage row, 0 when the rows are absent or folded
	planCount      int
	checkpointTop  int // line of the first checkpoint row, 0 when the rows are absent or folded
	checkpointRows int
	agentsTop      int // line of the first agents row, 0 when the rows are absent or folded
	agentsRows     int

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

// Scroll moves the content by delta rows and shows the scrollbar for a moment.
func (s *Sidebar) Scroll(delta int, now time.Time) {
	s.offset = clamp(s.offset+delta, s.total, s.view)
	s.shownUntil = now.Add(scrollbarHold)
}

// Page moves the content by whole pages and shows the scrollbar for a moment.
func (s *Sidebar) Page(pages int, now time.Time) {
	s.Scroll(pages*max(1, s.view-1), now)
}

// Top moves the content to its first row and shows the scrollbar for a moment.
func (s *Sidebar) Top(now time.Time) { s.Scroll(-s.total, now) }

// Bottom moves the content to its last row and shows the scrollbar for a moment.
func (s *Sidebar) Bottom(now time.Time) { s.Scroll(s.total, now) }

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

	atBottom := s.total > s.view && s.offset == s.total-s.view
	s.total, s.view, s.width = len(body), view, width

	if atBottom {
		s.offset = max(0, s.total-s.view)
	}

	s.head, s.skills, s.skillTop, s.heads, s.spots = len(lines), in.Live.Skills, laid.skillTop, heads, laid.spots

	if s.collapsed["Skills"] {
		s.skills = nil
	}

	s.planTop, s.planCount = laid.planTop, 0
	if laid.planTop > 0 && !s.collapsed[titlePlan] {
		s.planCount = len(in.Live.Quota.Windows)
	}

	s.checkpointTop, s.checkpointRows = laid.cpTop, s.shownRows(titleCheckpoints, laid.cpTop, laid.cpRows)

	s.agentsTop, s.agentsRows = laid.agTop, s.shownRows(titleAgents, laid.agTop, laid.agRows)

	s.offset = clamp(s.offset, s.total, s.view)

	start, end := s.offset, min(s.offset+view, len(body))
	visible := body[min(start, end):end]

	bar := style.Scrollbar{Total: len(body), View: view, Offset: s.offset}.Cells(p,
		in.Focused || in.Now.Before(s.shownUntil))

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
