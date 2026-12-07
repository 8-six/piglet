// The one place a clickable thing is made: it keeps the cells each clickable run covers, which run the pointer is over,
// and how a hovered run is painted, so a click target is registered, hovered and drawn the same way wherever it sits.

package frontend

import (
	"slices"
	"strings"

	"github.com/8-six/pig-crush/frontend/style"
)

// hotTarget is a clickable run of cells [From, To) on one screen row.
type hotTarget struct {
	ID       string
	Row      int
	From, To int
}

// hotMap holds the targets of the last frame and the hovered one; the zero value is ready. Rebuild it every frame:
// Reset, then Add each target while drawing.
type hotMap struct {
	targets []hotTarget
	masked  int // targets before this index lie under an overlay and cannot be hit
	hover   string
}

// hotID is the id of the target of a kind ("skill", "row", ...) and a name.
func hotID(kind, name string) string { return kind + ":" + name }

// hotSplit is the kind and the name of an id made by hotID; an id without a kind has the whole id as its kind.
func hotSplit(id string) (kind, name string) {
	kind, name, _ = strings.Cut(id, ":")

	return kind, name
}

// Reset forgets the targets of the last frame.
func (m *hotMap) Reset() { m.targets, m.masked = m.targets[:0], 0 }

// Mask hides every target added so far: an overlay drawn next covers them, so a pointer over it hits only what is added
// after.
func (m *hotMap) Mask() { m.masked = len(m.targets) }

// Add registers a clickable run.
func (m *hotMap) Add(t hotTarget) {
	if t.To > t.From {
		m.targets = append(m.targets, t)
	}
}

// At is the id of the target covering a cell, "" for none.
func (m *hotMap) At(row, col int) string {
	for _, t := range m.targets[m.masked:] {
		if t.Row == row && col >= t.From && col < t.To {
			return t.ID
		}
	}

	return ""
}

// SetHover marks the target under the pointer, "" for none, and reports whether that changed.
func (m *hotMap) SetHover(id string) bool {
	changed := m.hover != id
	m.hover = id

	return changed
}

// Prune drops a hover whose target is not in this frame, such as one under an overlay that has closed, and reports
// whether it did.
func (m *hotMap) Prune() bool {
	if m.hover == "" || slices.ContainsFunc(m.targets[m.masked:], func(t hotTarget) bool { return t.ID == m.hover }) {
		return false
	}

	m.hover = ""

	return true
}

// Hover is the id of the target under the pointer, "" for none.
func (m *hotMap) Hover() string { return m.hover }

// HoverOf is the name of the hovered target when it is of kind, "" otherwise.
func (m *hotMap) HoverOf(kind string) string {
	if k, name := hotSplit(m.hover); k == kind {
		return name
	}

	return ""
}

// Hovered reports whether id is the target under the pointer.
func (m *hotMap) Hovered(id string) bool { return id != "" && m.hover == id }

// Paint is text in the colour of token for the target id, shifted toward the foreground while the pointer is over it.
func (m *hotMap) Paint(p style.Palette, id string, token style.Token, text string) string {
	if m.Hovered(id) {
		return p.FgHover(token, text)
	}

	return p.Fg(token, text)
}
