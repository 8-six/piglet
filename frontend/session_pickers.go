package frontend

import (
	"slices"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/style"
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

// act asks PiG to act on a selector or settings node. PiG feeds the keys of an action through its input path, which
// offers them to HandleInput first, so for a moment the plain keys that arrive are PiG's own and pass through: the
// navigation keys of any action and, after a filter, the characters and backspaces it feeds. A key the user types in
// that moment also reaches PiG's filter, and the field follows PiG's query once typing pauses.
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

// filterKeys are the keys PiG feeds to turn the query old into next: backspaces for what differs, then the new text.
func filterKeys(old, next string) []string {
	from, to := []rune(old), []rune(next)
	common := 0

	for common < len(from) && common < len(to) && from[common] == to[common] {
		common++
	}

	out := make([]string, 0, len(from)+len(to)-2*common)

	for range len(from) - common {
		out = append(out, "\x7f")
	}

	for _, r := range to[common:] {
		out = append(out, string(r))
	}

	return out
}

// isFed reports a key PiG fed itself for an action: the next of a filter's characters and backspaces, or a plain
// navigation key just after any action.
func (s *session) isFed(input string, node fe.Node) bool {
	p := &s.picker

	if len(p.fed) > 0 && time.Now().Before(p.fedUntil) && (p.fed[0] == input || input == "\x08" && p.fed[0] == "\x7f") {
		p.fed = p.fed[1:]

		return true
	}

	if sel, ok := node.(fe.Selector); ok && navKeys[input] && s.nativeOrder(sel) {
		return true
	}

	return time.Now().Before(s.fedUntil) && navKeys[input]
}

// nativeOrder reports a selector drawn in PiG's own order, whose plain keys PiG can handle itself: one move for each
// key, with no highlight to send and none to echo.
func (s *session) nativeOrder(n fe.Selector) bool {
	arranged := s.themePicker(n)

	return slices.EqualFunc(n.Items, arranged.Items, func(a, b fe.SelectorItem) bool { return a.ID == b.ID })
}

// scheduleFilter asks PiG for the filter field's text once typing pauses, so a burst of keys is one action.
func (s *session) scheduleFilter(node string) {
	p := &s.picker
	p.filterNode = node

	if p.filterTimer != nil {
		p.filterTimer.Stop()
	}

	p.filterTimer = time.AfterFunc(filterDelay, s.flushFilter)
}

// flushFilter sends the pending filter, unless the dialog it was typed in has gone.
func (s *session) flushFilter() {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, _, ok := s.pickerNode()
	if s.closed || !ok || id != s.picker.filterNode {
		return
	}

	s.act(fe.Action{Node: id, Kind: fe.Filter, Value: s.picker.filter.String()})
}

// pickerInput takes the keys while a selector or settings list shows; PiG's own handling does not read every key form
// the kitty protocol sends, so the frontend decodes them and drives PiG through Env.Act. It leaves terminal replies and
// ctrl+c to PiG.
func (s *session) pickerInput(input string) bool {
	id, node, ok := s.pickerNode()
	if !ok || s.env.Act == nil || s.isFed(input, node) {
		return false
	}

	key, isKey := keys.Parse(input)
	if !isKey {
		return false
	}

	if key.Release {
		return true
	}

	switch n := node.(type) {
	case fe.Selector:
		return s.selectorKey(id, n, key)
	case fe.Settings:
		return s.settingsKey(id, n, key)
	default:
		return false
	}
}

// filterKey edits the filter field with a key and, when the text changed, asks PiG to filter by it. It reports whether
// the key was a filter key.
func (s *session) filterKey(node string, key keys.Key) bool {
	p := &s.picker

	switch {
	case key.Char("c") && p.filter.HasSelection():
		s.copySelection(p.filter)

		return true
	case key.Char("x") && p.filter.HasSelection():
		s.copySelection(p.filter)
		p.filter.DeleteSelection()
	default:
		before := p.filter.String()

		if !p.filter.Press(key) {
			return false
		}

		p.typed = time.Now()

		if p.filter.String() == before {
			return true
		}
	}

	p.typed = time.Now()

	s.scheduleFilter(node)

	return true
}

// selectorKey drives a PiG selector.
func (s *session) selectorKey(id string, n fe.Selector, key keys.Key) bool {
	s.syncFilter(id+"/selector", n.Query)

	switch {
	case n.Confirm != "":
		return s.confirmKey(id, key)
	case key.Char("c"):
		return s.picker.filter.HasSelection() && s.filterKey(id, key)
	case s.selectorCommand(id, n, key):
	case n.Searchable:
		s.filterKey(id, key)
	default:
	}

	return true
}

// selectorCommand carries out the keys that are never filter text: choosing, leaving, moving and switching tabs. It
// reports whether the key was one.
func (s *session) selectorCommand(id string, n fe.Selector, key keys.Key) bool {
	n = s.themePicker(n)

	current := s.current(n.Selected)

	cmd := dialog.Bind(key)

	switch cmd { //nolint:exhaustive // the other commands are filter text or nothing
	case dialog.CmdClose:
		s.act(fe.Action{Node: id, Kind: fe.Dismiss})
	case dialog.CmdSelect:
		s.act(fe.Action{Node: id, Kind: fe.Choose, Item: current})
	case dialog.CmdNextTab, dialog.CmdPrevTab:
		s.switchTab(id, n, tabDelta(key))
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown:
		s.moveSelection(id, n, current, cmd)
	case dialog.CmdTop, dialog.CmdBottom:
		if n.Searchable {
			return false
		}

		s.moveSelection(id, n, current, cmd)
	case dialog.CmdLeft, dialog.CmdRight:
		if n.Searchable || len(n.Tabs) < minTabs {
			return false
		}

		s.switchTab(id, n, tabDelta(key))
	default:
		return false
	}

	return true
}

// tabDelta is -1 for the keys that go back (shift+tab, left) and 1 for the others.
func tabDelta(key keys.Key) int {
	if key.Shift || key.Name == keys.Left {
		return -1
	}

	return 1
}

// confirmKey answers a selector's yes or no question.
func (s *session) confirmKey(id string, key keys.Key) bool {
	switch {
	case key.Char("c"):
		return false
	case key.Name == keys.Enter, key.Plain() && key.Text == "y":
		s.act(fe.Action{Node: id, Kind: fe.Choose})
	case key.Name == keys.Escape, key.Plain() && key.Text == "n":
		s.act(fe.Action{Node: id, Kind: fe.Dismiss})
	default:
	}

	return true
}

// moveSelection highlights the item an arrow, page, home or end command leads to.
func (s *session) moveSelection(node string, n fe.Selector, current string, cmd dialog.Command) {
	at := slices.IndexFunc(n.Items, func(item fe.SelectorItem) bool { return item.ID == current })

	if to := dialog.Step(len(n.Items), at, cmd); to >= 0 {
		s.highlight(node, n, n.Items[to].ID)
	}
}

// switchTab shows the tab delta places from the current one, wrapping around.
func (s *session) switchTab(id string, n fe.Selector, delta int) {
	if len(n.Tabs) < minTabs {
		return
	}

	at := 0

	for i, tab := range n.Tabs {
		if tab.ID == n.Tab {
			at = i
		}
	}

	next := n.Tabs[(at+delta+len(n.Tabs))%len(n.Tabs)]
	s.act(fe.Action{Node: id, Kind: fe.SwitchTab, Item: next.ID})
}

// themePicker arranges a theme selector as the crush extension's base24 package describes its themes, and gives the
// modal the swatches to draw; any other selector comes back as it was.
func (s *session) themePicker(n fe.Selector) fe.Selector {
	entries := s.live.themeEntries(s.env.Getenv)
	n = themeArrange(n, entries)
	s.modal.Swatches = nil

	if !s.live.cfg.ShowSwatches() {
		return n
	}

	for _, item := range n.Items {
		if entry, ok := entries[item.ID]; ok && len(entry.Swatch) > 0 {
			if s.modal.Swatches == nil {
				s.modal.Swatches = map[string]string{}
			}

			s.modal.Swatches[item.ID] = style.Swatch(entry.Swatch)
		}
	}

	return n
}

// themeName is the scheme's name for a Base24 theme id, and any other value as it is.
func (s *session) themeName(value string) string {
	if entry, ok := s.live.themeEntries(s.env.Getenv)[value]; ok && entry.Name != "" {
		return entry.Name
	}

	return value
}
