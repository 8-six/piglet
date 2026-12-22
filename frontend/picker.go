package frontend

import (
	"slices"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/editor"
)

const (
	// pendingLife is how long a request to PiG counts as the node's state: PiG shows its result a frame later, and keys
	// typed before that frame still build on it.
	pendingLife = 400 * time.Millisecond

	fedLife     = time.Second            // how long the keys of a filter action stay expected
	filterDelay = 30 * time.Millisecond  // typing pauses this long before the filter is sent
	fedWindow   = 150 * time.Millisecond // how long after an action the plain keys are PiG's own
	fedPerKey   = 4 * time.Millisecond   // added to that window for each key a highlight makes PiG feed back
	flightBase  = 200 * time.Millisecond // how long a highlight is assumed in flight, plus fedPerKey for each key
	minTabs     = 2                      // a single view needs no tabs
)

// pickerState is what the frontend remembers about the selector or settings PiG shows: the filter text it edits itself
// (PiG only takes a whole query), and what it asked PiG for that no frame shows yet.
type pickerState struct {
	node   string // id and kind of the node the fields belong to
	filter editor.Field
	typed  time.Time // when the filter was last edited here

	sent        string    // the query PiG was last asked for
	fed         []string  // the keys of a filter action that PiG has yet to feed back
	fedUntil    time.Time // when those keys stop being expected
	filterNode  string    // the node a scheduled filter is for
	filterTimer *time.Timer

	target   string // item a highlight was asked for
	targetAt time.Time

	// A jump is in flight while PiG feeds back the keys of a highlight; a move asked meanwhile waits in queued, so two
	// highlights never overlap and overshoot (a key past an end would wrap the list round).
	flight      string
	flightUntil time.Time
	queued      string

	set settingsUI
}

// isPickerEntry reports a dock entry that is PiG's selector or settings list.
func isPickerEntry(e entry) bool {
	switch e.node.(type) {
	case fe.Selector, fe.Settings:
		return true
	default:
		return false
	}
}

// pickerNode is the dock's selector or settings node.
//
//nolint:ireturn // nodes are an SDK interface
func (s *session) pickerNode() (id string, node fe.Node, ok bool) {
	for _, e := range s.dock {
		switch e.node.(type) {
		case fe.Selector, fe.Settings:
			return e.id, e.node, true
		default:
		}
	}

	if s.localSettings {
		return localSettingsID, s.localSettingsNode(), true
	}

	return "", nil, false
}

// syncFilter makes the filter field follow PiG's query unless it was edited here a moment ago.
func (s *session) syncFilter(node, query string) {
	p := &s.picker
	if p.node != node {
		p.node, p.filter, p.target, p.typed = node, editor.NewField(query), "", time.Time{}
		p.sent = query

		return
	}

	if p.filter.String() != query && time.Since(p.typed) > pendingLife {
		p.filter, p.sent = editor.NewField(query), query
	}
}

// filterInput is the filter field as the dialog draws it.
func (s *session) filterInput() *dialog.Input {
	f := s.picker.filter

	return &dialog.Input{Text: f.String(), Cursor: f.Cursor, Anchor: f.Anchor}
}

// current is the item a move starts from: the one a highlight was just asked for, else PiG's selection.
func (s *session) current(selected string) string {
	if s.picker.target != "" && (s.inFlight(selected) || time.Since(s.picker.targetAt) < pendingLife) {
		return s.picker.target
	}

	return selected
}

// inFlight reports a highlight whose keys PiG has yet to apply: its target is not selected and its time is not up.
func (s *session) inFlight(selected string) bool {
	p := &s.picker

	return p.flight != "" && selected != p.flight && time.Now().Before(p.flightUntil)
}

// settle sends the move that waited for the last highlight to land; it runs on every frame of a selector.
func (s *session) settle(node string, n fe.Selector) {
	p := &s.picker
	if p.queued == "" || s.inFlight(n.Selected) {
		return
	}

	item := p.queued
	p.queued, p.flight = "", ""

	s.highlightFrom(node, n, item)
}

// highlight asks PiG to move its selection to item, or queues the ask while an earlier highlight is in flight.
func (s *session) highlight(node string, n fe.Selector, item string) {
	p := &s.picker
	p.target, p.targetAt = item, time.Now()

	if s.inFlight(n.Selected) {
		p.queued = item

		return
	}

	s.highlightFrom(node, n, item)
}

// highlightFrom sends the Highlight action; PiG feeds one arrow key back for each row between the selection and item.
func (s *session) highlightFrom(node string, n fe.Selector, item string) {
	p := &s.picker
	at := slices.IndexFunc(n.Items, func(it fe.SelectorItem) bool { return it.ID == n.Selected })
	to := slices.IndexFunc(n.Items, func(it fe.SelectorItem) bool { return it.ID == item })
	keysBack := 0

	if at >= 0 && to >= 0 {
		keysBack = max(at-to, to-at)
	}

	p.flight, p.flightUntil = item, time.Now().Add(flightBase+time.Duration(keysBack)*fedPerKey)
	s.actKeys(fe.Action{Node: node, Kind: fe.Highlight, Item: item}, keysBack)
}

// navKeys are the plain keys PiG feeds to move, choose, close or switch tabs.
//
//nolint:gochecknoglobals // fixed key set
var navKeys = map[string]bool{"\x1b[A": true, "\x1b[B": true, "\r": true, "\x1b": true, "\t": true, "\x1b[Z": true}

// act asks PiG to act on a selector or settings node.
func (s *session) act(action fe.Action) { s.actKeys(action, 0) }

// actKeys is act for an action that makes PiG feed back keysBack more keys than a single press would.
func (s *session) actKeys(action fe.Action, keysBack int) {
	if action.Node == localSettingsID {
		s.actLocal(action)

		return
	}

	now := time.Now()
	p := &s.picker

	if action.Kind == fe.Filter {
		if now.After(p.fedUntil) {
			p.fed = nil
		}

		p.fed = append(p.fed, filterKeys(p.sent, action.Value)...)
		p.sent, p.fedUntil = action.Value, now.Add(fedLife)
	}

	s.fedUntil = now.Add(fedWindow + time.Duration(keysBack)*fedPerKey)
	s.env.Act(action)
}
