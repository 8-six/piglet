package agents

import (
	"slices"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/keys"
)

// Action is what the frontend does after a key in the overlay.
type Action int

// The actions of [View.Key]. SwitchMode and StopRun are silent commands the frontend sends to PiG: only the extension
// can change its mode or stop a run.
const (
	None Action = iota
	Close
	SwitchMode
	StopRun
)

//nolint:gochecknoglobals // fixed hints
var (
	hintOpen   = dialog.Hint{Key: dialog.KeyEnter, Desc: "open"}
	hintMode   = dialog.Hint{Key: "m", Desc: "switch mode"}
	hintStop   = dialog.Hint{Key: "x", Desc: "stop"}
	listHint   = []dialog.Hint{dialog.HintChoose, hintOpen, dialog.HintClose}
	scrollHint = []dialog.Hint{dialog.HintScroll, dialog.HintPages, dialog.HintBack}
)

// Click focuses the row at index and opens its page.
func (v *View) Click(index int) {
	if v.Detailed() || index < 0 || index >= len(v.items()) {
		return
	}

	v.Cursor = index
	v.activate()
}

// Key handles one key press. taken is false for what must reach PiG: terminal replies and ctrl+c.
func (v *View) Key(input string) (act Action, taken bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return None, false
	}

	if k.Release {
		return None, true
	}

	if k.Plain() {
		return v.plain(k.Text), true
	}

	cmd := dialog.Bind(k)

	if cmd == dialog.CmdClose || (k.Name == keys.Backspace && v.Detailed()) {
		if v.back() {
			return Close, true
		}

		return None, true
	}

	v.command(cmd)

	return None, true
}

// plain handles a printable key: the actions, q to leave and the reading keys.
func (v *View) plain(text string) Action {
	switch text {
	case "q":
		if v.back() {
			return Close
		}
	case "m":
		if it, ok := v.current(); ok && !it.isRun && it.mode.Primary() {
			return SwitchMode
		}
	case "x":
		if it, ok := v.current(); ok && it.isRun && it.run.Live() {
			return StopRun
		}
	default:
		v.command(dialog.ReadingCommand(text))
	}

	return None
}

func (v *View) command(cmd dialog.Command) {
	if v.Detailed() {
		v.scrollPage(cmd)

		return
	}

	switch cmd { //nolint:exhaustive // only the moves and select act on the list
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		v.Cursor = max(dialog.Step(len(v.items()), v.Cursor, cmd), 0)
		v.Follow()
	case dialog.CmdSelect, dialog.CmdRight:
		v.activate()
	default:
	}
}

func (v *View) scrollPage(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moves scroll
	case dialog.CmdUp:
		v.Scroll(-1)
	case dialog.CmdDown:
		v.Scroll(1)
	case dialog.CmdPageUp:
		v.Page(-1)
	case dialog.CmdPageDown:
		v.Page(1)
	case dialog.CmdTop:
		v.Top()
	case dialog.CmdBottom:
		v.Bottom()
	case dialog.CmdLeft:
		v.back()
	default:
	}
}

// hints are the footer keys of the page; the actions show only where they can act.
func (v *View) hints() []dialog.Hint {
	base := listHint
	if v.Detailed() {
		base = scrollHint
	}

	it, ok := v.current()
	if !ok {
		return base
	}

	out := slices.Clone(base[:len(base)-1])

	switch {
	case it.isRun && it.run.Live():
		out = append(out, hintStop)
	case !it.isRun && it.mode.Primary():
		out = append(out, hintMode)
	default:
	}

	return append(out, base[len(base)-1])
}
