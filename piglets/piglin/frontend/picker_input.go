package frontend

import (
	"slices"
	"strconv"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/keys"
)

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

// isFed reports a key PiG fed for an action.
func (s *session) isFed(input string, node fe.Node) bool {
	p := &s.picker

	if len(p.fed) > 0 && time.Now().Before(p.fedUntil) && (p.fed[0] == input || input == "\x08" && p.fed[0] == "\x7f") {
		p.fed = p.fed[1:]

		return true
	}

	if input == "\t" || input == treeViewKey {
		return s.isFedTurn()
	}

	_, isSelector := node.(fe.Selector)

	return navKeys[input] && (isSelector || time.Now().Before(s.fedUntil))
}

// isFedTurn counts off one of the keys PiG feeds to turn the views of a list.
func (s *session) isFedTurn() bool {
	p := &s.picker
	if p.turns == 0 || time.Now().After(s.fedUntil) {
		return false
	}

	p.turns--

	return true
}

// treeViewKey is ctrl+o, which PiG feeds to turn the view of its session tree.
const treeViewKey = "\x0f"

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

// pickerInput handles keys for a selector: PiG misses some kitty key forms.
func (s *session) pickerInput(input string) bool {
	id, node, ok := s.pickerNode()
	if !ok || s.env.Act == nil {
		return false
	}

	// PiG feeds this key to close a dialog, which nothing asks for while its filter has text.
	if input == "\x1b" && s.clearFilter(id) {
		return true
	}

	if s.isFed(input, node) {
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

// filterKey edits the filter field with a key and, when the text changed, asks PiG to filter by it.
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
//
//nolint:cyclop // one branch per key of the selector
func (s *session) selectorKey(id string, n fe.Selector, key keys.Key) bool {
	s.syncFilter(id+"/selector", n.Query)

	switch {
	case n.Confirm != "":
		return s.confirmKey(id, key)
	case dialog.Numbered(n) && key.Name == keys.Text && !key.Ctrl && !key.Alt && len(key.Text) == 1 &&
		key.Text >= "1" && int(key.Text[0]-'0') <= len(n.Items):
		s.act(fe.Action{Node: id, Kind: fe.Choose, Item: n.Items[key.Text[0]-'1'].ID}) // a digit answers at once
	case key.Char("c"):
		return s.picker.filter.HasSelection() && s.filterKey(id, key)
	case s.askKey(n, key), s.selectorCommand(id, n, key):
	case n.Searchable:
		s.filterKey(id, key)
	case !dialog.IsPermission(n) && key.Plain():
		s.readingKey(id, n, readingKeys[key.Text])
	default:
	}

	return true
}

// readingKey carries out a viewer's keys in a list that has no filter to type in.
func (s *session) readingKey(id string, n fe.Selector, cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // the other commands have no reading key
	case dialog.CmdNone:
	case dialog.CmdClose:
		s.act(fe.Action{Node: id, Kind: fe.Dismiss})
	default:
		s.moveSelection(id, n, s.current(n.Selected), cmd)
	}
}

// selectorCommand carries out the keys that are never filter text: choosing, leaving, moving and switching tabs.
func (s *session) selectorCommand(id string, n fe.Selector, key keys.Key) bool {
	current := s.current(n.Selected)

	cmd := dialog.Bind(key)

	switch cmd { //nolint:exhaustive // the other commands are filter text or nothing
	case dialog.CmdClose:
		s.settingsEscape(id)
	case dialog.CmdSelect:
		s.act(fe.Action{Node: id, Kind: fe.Choose, Item: current})
	case dialog.CmdNextTab, dialog.CmdPrevTab:
		s.switchTab(id, n, tabDelta(key))
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown:
		s.moveSelection(id, n, current, cmd)
	case dialog.CmdTop, dialog.CmdBottom:
		if s.picker.filter.String() != "" { // they move in the filter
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
	case switchesButton(key):
		s.modal.Refuse = !s.modal.Refuse
		_ = s.paint() // a failed repaint is retried by the next one
	case key.Name == keys.Enter && !s.modal.Refuse, key.Plain() && key.Text == "y":
		s.modal.Refuse = false
		s.act(fe.Action{Node: id, Kind: fe.Choose})
	case key.Name == keys.Enter, key.Name == keys.Escape, key.Plain() && key.Text == "n":
		s.modal.Refuse = false
		s.act(fe.Action{Node: id, Kind: fe.Dismiss})
	default:
	}

	return true
}

// switchesButton reports the keys that move between the two buttons of a question.
func switchesButton(key keys.Key) bool {
	return key.Name == keys.Tab || key.Name == keys.Left || key.Name == keys.Right
}

// moveSelection highlights the item an arrow, page, home or end command leads to.
func (s *session) moveSelection(node string, n fe.Selector, current string, cmd dialog.Command) {
	at := slices.IndexFunc(n.Items, func(item fe.SelectorItem) bool { return item.ID == current })

	if to := dialog.Step(len(n.Items), at, cmd); to >= 0 {
		s.highlight(node, n, n.Items[to].ID)
	}
}

// turnKeys is how many moves' time PiG gets for one turn of a view, as it draws each.
const turnKeys = 25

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
	s.picker.turns = 1

	if delta < 0 { // PiG only turns forward
		s.picker.turns = len(n.Tabs) - 1
	}

	s.actKeys(fe.Action{Node: id, Kind: fe.SwitchTab, Item: next.ID}, s.picker.turns*turnKeys)
}

// pickerClick acts on a click in a dialog the frontend owns and reports whether it took it.
func (s *session) pickerClick(p pane, at mousePoint, count int) bool {
	if p.id.kind != paneModal || s.viewerOpen() {
		return false
	}

	block := s.mouse.blocks[p.id.index]

	tab, err := strconv.Atoi(s.hotName(at, kindTab))
	if err == nil {
		return s.settingsClick(tab, "", count)
	}

	if block.List == nil || block.List.Node != "" {
		return false
	}

	s.settingsClick(-1, s.hotName(at, kindRow), count)

	return true
}
