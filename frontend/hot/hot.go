// Package hot is the one place a clickable thing is made: it keeps the cells each clickable run covers, which run the
// pointer is over, and how a hovered run is painted, so a click target is registered, hovered and drawn the same way
// wherever it sits.
package hot

import (
	"slices"
	"strings"

	"github.com/8-six/pig-crush/frontend/style"
)

// Target is a clickable run of cells [From, To) on one screen row.
type Target struct {
	ID       string
	Row      int
	From, To int
}

// Map holds the targets of the last frame and the hovered one; the zero value is ready. Rebuild it every frame: Reset,
// then Add each target while drawing.
type Map struct {
	targets []Target
	masked  int // targets before this index lie under an overlay and cannot be hit
	hover   string
}

// ID is the id of the target of a kind ("skill", "row", ...) and a name.
func ID(kind, name string) string { return kind + ":" + name }

// Split is the kind and the name of an id made by ID; an id without a kind has the whole id as its kind.
func Split(id string) (kind, name string) {
	kind, name, _ = strings.Cut(id, ":")

	return kind, name
}

// Reset forgets the targets of the last frame.
func (m *Map) Reset() { m.targets, m.masked = m.targets[:0], 0 }

// Mask hides every target added so far: an overlay drawn next covers them, so a pointer over it hits only what is added
// after.
func (m *Map) Mask() { m.masked = len(m.targets) }

// Add registers a clickable run.
func (m *Map) Add(t Target) {
	if t.To > t.From {
		m.targets = append(m.targets, t)
	}
}

// At is the id of the target covering a cell, "" for none.
func (m *Map) At(row, col int) string {
	for _, t := range m.targets[m.masked:] {
		if t.Row == row && col >= t.From && col < t.To {
			return t.ID
		}
	}

	return ""
}

// SetHover marks the target under the pointer, "" for none, and reports whether that changed.
func (m *Map) SetHover(id string) bool {
	changed := m.hover != id
	m.hover = id

	return changed
}

// Prune drops a hover whose target is not in this frame, such as one under an overlay that has closed, and reports
// whether it did.
func (m *Map) Prune() bool {
	if m.hover == "" || slices.ContainsFunc(m.targets[m.masked:], func(t Target) bool { return t.ID == m.hover }) {
		return false
	}

	m.hover = ""

	return true
}

// Hover is the id of the target under the pointer, "" for none.
func (m *Map) Hover() string { return m.hover }

// HoverOf is the name of the hovered target when it is of kind, "" otherwise.
func (m *Map) HoverOf(kind string) string {
	if k, name := Split(m.hover); k == kind {
		return name
	}

	return ""
}

// Hovered reports whether id is the target under the pointer.
func (m *Map) Hovered(id string) bool { return id != "" && m.hover == id }

// Paint is text in the colour of token for the target id, shifted toward the foreground while the pointer is over it.
func (m *Map) Paint(p style.Palette, id string, token style.Token, text string) string {
	if m.Hovered(id) {
		return p.FgHover(token, text)
	}

	return p.Fg(token, text)
}
