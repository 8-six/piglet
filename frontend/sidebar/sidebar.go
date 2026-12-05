package sidebar

import (
	"strings"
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
	skills         []Skill
	heads          map[string]int // line of each section header in the content

	collapsed map[string]bool // titles of the sections folded to their header
}

// Collapsed is the titles of the folded sections, for Input.
func (s *Sidebar) Collapsed() map[string]bool { return s.collapsed }

// Toggle folds a section to its header, or unfolds it.
func (s *Sidebar) Toggle(title string) {
	if s.collapsed == nil {
		s.collapsed = map[string]bool{}
	}

	if s.collapsed[title] {
		delete(s.collapsed, title)
	} else {
		s.collapsed[title] = true
	}
}

// SectionAt is the title of the section whose header is drawn on a row of the sidebar pane, as of the last Render.
func (s *Sidebar) SectionAt(row int) (string, bool) {
	if row < s.head || row >= s.head+s.view {
		return "", false
	}

	line := row - s.head + s.offset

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
	lines := logoLines(p, inner, height, in.Version)
	lines = lines[:min(len(lines), height)]

	in.Collapsed = s.collapsed

	body, heads := build(p, in, inner)
	view := height - len(lines)

	s.total, s.view = len(body), view
	s.head, s.skills, s.skillTop, s.heads = len(lines), in.Live.Skills, len(body)-len(in.Live.Skills), heads

	if s.collapsed["Skills"] {
		s.skills = nil
	}

	s.offset = clamp(s.offset, s.total, s.view)

	start, end := s.offset, min(s.offset+view, len(body))
	visible := body[min(start, end):end]

	showBar := len(body) > view && in.Now.Before(s.shownUntil)
	thumbStart, thumbSize := thumb(len(body), view, s.offset)

	for i, line := range visible {
		line = ansi.Truncate(line, inner, "")

		if showBar {
			cell := p.Fg(style.Separator, style.ScrollbarTrack)
			if i >= thumbStart && i < thumbStart+thumbSize {
				cell = p.Fg(style.Secondary, style.ScrollbarThumb)
			}

			line += strings.Repeat(" ", max(0, width-1-ansi.StringWidth(line))) + "\x1b[0m" + cell
		}

		lines = append(lines, line)
	}

	return lines
}

func clamp(offset, total, view int) int {
	return min(max(offset, 0), max(0, total-view))
}

// thumb is where the scrollbar's thumb starts and how tall it is in a track of view rows over total rows.
func thumb(total, view, offset int) (start, size int) {
	if total <= view || view <= 0 {
		return 0, 0
	}

	size = max(1, view*view/total)

	if room, limit := view-size, total-view; room > 0 {
		start = min(room, offset*room/limit)
	}

	return start, size
}
