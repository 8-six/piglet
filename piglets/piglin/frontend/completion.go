package frontend

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/style"
	"github.com/8-six/piglin/frontend/truncate"
)

// completion is the open list of `/` and `@`, which our PiG reports as a selector beside the editor. It is a type of
// its own, so nothing takes it for a dialog.
type completion struct{ fe.Selector }

// completionID is the list's node in the dock, from patches/tui/completion-node.patch.
const completionID = "completion"

// asCompletion gives the completion list its own type.
func asCompletion(op fe.Op) fe.Op {
	if n, ok := op.Node.(fe.Selector); ok && op.ID == completionID {
		op.Node = completion{n}
	}

	return op
}

// completion is the open list, if there is one.
func (s *session) completion() (completion, bool) {
	for _, e := range s.dock {
		if n, ok := e.node.(completion); ok && len(n.Items) > 0 {
			return n, true
		}
	}

	return completion{}, false
}

// pickedCommand is the command name the open list has highlighted, "" while it lists anything else.
func (s *session) pickedCommand() string {
	n, ok := s.completion()
	if !ok || !strings.HasPrefix(n.Query, "/") {
		return ""
	}

	return n.Items[n.at()].Label
}

// at is the position of the highlighted item.
func (n completion) at() int {
	for i, item := range n.Items {
		if item.ID == n.Selected {
			return i
		}
	}

	return 0
}

// window is the run of items shown in rows lines around the highlighted one, and whether a counter follows them.
func (n completion) window(rows int) (from, to int, counted bool) {
	if len(n.Items) <= rows {
		return 0, len(n.Items), false
	}

	rows = max(1, rows-1)
	from = min(max(0, n.at()-rows/2), len(n.Items)-rows) // the highlighted row stays in the middle

	return from, from + rows, true
}

const (
	completionGap   = 2 // cells between a name and its description
	completionShare = 2 // names take at most one part in this many of the width
)

// putCompletion draws the completion list above the editor.
func (s *session) putCompletion(grid [][]segment, geo layout.Geometry) {
	n, ok := s.completion()
	if !ok {
		return
	}

	area := layout.Popup(geo, len(n.Items))
	if area.H <= 0 {
		return
	}

	from, to, counted := n.window(area.H)
	names := 0

	for _, item := range n.Items[from:to] {
		names = max(names, ansi.StringWidth(item.Label))
	}

	names = min(names, area.W/completionShare)
	lines := make([]string, 0, area.H)

	for i, item := range n.Items[from:to] {
		id := hotID(kindCompletion, item.ID)
		s.hot.Add(hotTarget{ID: id, Row: area.Y + i, From: area.X, To: area.X + area.W})
		lines = append(lines, s.completionRow(n, item, names, area.W))
	}

	if counted {
		counter := strconv.Itoa(n.at()+1) + "/" + strconv.Itoa(len(n.Items)) + " "
		lines = append(lines, padLeft(s.palette.Fg(style.TextMuted, counter), area.W))
	}

	s.mouse.panes = append(s.mouse.panes, pane{id: paneID{kind: paneCompletion}, area: area})

	if above := area.Y - 1; above >= 0 {
		grid[above] = nil // a blank row parts the list from the chat
	}

	for i, line := range lines {
		grid[area.Y+i] = cover(grid[area.Y+i], area.X, line+style.Reset, s.columns)
	}
}

// argumentHint is what PiG writes before the description of a command that takes an argument, "<name>|list — ".
var argumentHint = regexp.MustCompile(`^[<\[].*? — `)

// commandWords are descriptions of PiG's commands that name PiG or a word the design kit does not use, and ours.
var commandWords = map[string]string{ //nolint:gochecknoglobals // read-only mapping
	"Quit pig": "Quit piglin",
	"Export a bug report to attach to a PiG issue": "Write a bug report as a zip file",
	"Set thinking level":                           "Set the reasoning effort",
	"Select model (opens selector UI)":             "Choose the model",
	"Navigate session tree (switch branches)":      "Switch to another branch of the session",
	"Open settings menu":                           "Open the settings",
	"Manually compact the session context":         "Compact the context now",
	"Copy last agent message to clipboard":         "Copy the last reply",
}

// completionRow is one item of n: its name in a column of names cells, then its description.
func (s *session) completionRow(n completion, item fe.SelectorItem, names, width int) string {
	marker := strings.Repeat(" ", dialog.RowGutter) // the names start where the composer's text does
	if item.ID == n.Selected {
		marker = " " + icon.Cursor.Lead()
	}

	name := marker + pad(truncate.End(item.Label, names), names)
	hint := argumentHint.ReplaceAllString(item.Detail, "")
	words := strings.Fields(cmp.Or(commandWords[hint], hint))
	detail := strings.Repeat(" ", completionGap) + strings.Join(words, " ")
	detail = pad(truncate.End(detail, max(0, width-ansi.StringWidth(name)-1)), width-ansi.StringWidth(name))

	switch {
	case item.ID == n.Selected:
		return s.palette.Fill(style.SelBg, style.SelFg, name+detail)
	case s.hot.Hovered(hotID(kindCompletion, item.ID)):
		return s.palette.FgHover(style.Text, name) + s.palette.FgHover(style.TextMuted, detail)
	default:
		return s.palette.Fg(style.Text, name) + s.palette.Fg(style.TextMuted, detail)
	}
}

// pad fills text to width cells.
func pad(text string, width int) string {
	return text + strings.Repeat(" ", max(0, width-ansi.StringWidth(text)))
}

func padLeft(text string, width int) string {
	return strings.Repeat(" ", max(0, width-ansi.StringWidth(text))) + text
}

// completionClick chooses the item under a press and reports whether there was one.
func (s *session) completionClick(at mousePoint) bool {
	item := s.hotName(at, kindCompletion)
	if item == "" || s.env.Act == nil {
		return false
	}

	n, ok := s.completion()
	if !ok {
		return false
	}

	for _, choice := range n.Items {
		if choice.ID != item {
			continue
		}

		if s.asksToQuit(choice.Label) {
			return true
		}

		if open := s.ownCommand(choice.Label); open != nil && s.pickedCommand() != "" {
			if ed, composing := editorNode(s.dock); composing {
				s.env.Edit(editor.ClearEdit(ed.Text))
			}

			open()

			return true
		}
	}

	s.act(fe.Action{Node: completionID, Kind: fe.Choose, Item: item})

	return true
}

// completionWheel moves the highlight by delta items and stops at the ends.
func (s *session) completionWheel(delta int) {
	n, ok := s.completion()
	if !ok || s.env.Act == nil {
		return
	}

	at := n.at()
	if to := min(max(at+delta, 0), len(n.Items)-1); to != at {
		s.act(fe.Action{Node: completionID, Kind: fe.Highlight, Item: n.Items[to].ID})
	}
}
