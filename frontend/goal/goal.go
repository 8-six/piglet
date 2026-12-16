// Package goal is the Goal overlay and the crush-goal report behind it.
package goal

import (
	"fmt"
	"strings"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/style"
)

// Data is the crush-goal report: the state the extension publishes on pig-crush:goal.
type Data struct {
	Text       string `json:"text"`
	Status     string `json:"status"`
	Turns      int    `json:"turns"`
	MaxTurns   int    `json:"maxTurns"`
	Tokens     int    `json:"tokens"`
	MaxTokens  int    `json:"maxTokens"`
	CreatedAt  int64  `json:"createdAt,omitempty"`
	UpdatedAt  int64  `json:"updatedAt,omitempty"`
	StopReason string `json:"stopReason,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// Shown reports whether the sidebar and overlay have a goal to show.
func (d Data) Shown() bool {
	return d.Status != "" && d.Status != "cleared" && d.Text != ""
}

// Action is what the frontend does after a key in the overlay.
type Action int

// The actions of [View.Key].
const (
	None Action = iota
	Close
	Send
)

// View is the Goal overlay. The zero value is ready; Open resets it.
type View struct {
	dialog.Pane // the page scrolls; Scroll, Page, Top and Bottom are its keys

	Data  Data
	input *editor.Field
	send  string
}

// Open starts at the top of the goal page with no edit input.
func (v *View) Open() {
	*v = View{Data: v.Data}
}

// Command is the /goal command to send after a [Send] action.
func (v *View) Command() string { return v.send }

// Editing reports whether the edit input is open.
func (v *View) Editing() bool { return v.input != nil }

// Key handles one key press. taken is false for what must reach PiG: terminal replies and ctrl+c.
func (v *View) Key(input string) (Action, bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return None, false
	}

	if k.Release {
		return None, true
	}

	v.send = ""

	if v.input != nil {
		return v.inputKey(k), true
	}

	if k.Plain() {
		return v.plain(k.Text), true
	}

	return v.named(k), true
}

func (v *View) inputKey(k keys.Key) Action {
	switch k.Name { //nolint:exhaustive // other keys edit the input
	case keys.Escape:
		v.input = nil

		return None
	case keys.Enter:
		text := strings.TrimSpace(v.input.String())
		if text == "" {
			return None
		}

		v.input = nil

		return v.emit("/goal edit " + text)
	default:
		v.input.Press(k)

		return None
	}
}

func (v *View) plain(text string) Action {
	switch strings.ToLower(text) {
	case "q":
		return Close
	case "p":
		return v.emit(v.toggle())
	case "c":
		return v.emit("/goal clear")
	case "e":
		field := editor.NewField(v.Data.Text)
		v.input = &field
	case "j":
		v.Scroll(1)
	case "k":
		v.Scroll(-1)
	default:
	}

	return None
}

// toggle is the pause or resume command for the current status.
func (v *View) toggle() string {
	if v.Data.Status == "active" {
		return "/goal pause"
	}

	return "/goal resume"
}

func (v *View) named(k keys.Key) Action {
	cmd := dialog.Bind(k)

	if cmd == dialog.CmdClose {
		return Close
	}

	switch cmd { //nolint:exhaustive // only the moving commands scroll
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
	default:
	}

	return None
}

func (v *View) emit(cmd string) Action {
	v.send = cmd

	return Send
}

const (
	pad      = 1
	barCells = 1 // the scrollbar column
	keyWidth = 8
)

// Render draws the overlay centred in area.
func (v *View) Render(palette style.Palette, area dialog.Area) dialog.Block {
	width, height := dialog.Size(area)
	text := max(1, width-dialog.BorderCells-pad*2-barCells)

	lines, title := v.page(palette, text)

	v.Fit(len(lines), height)
	v.Reveal(nil, -1)

	frame := dialog.Render(palette, width, dialog.Frame{
		Title: title, TitleInfo: v.titleInfo(palette), Parts: v.Visible(palette, lines, text, pad),
		Help: dialog.HelpLine(palette, v.hints(), width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(frame))

	return dialog.Block{Lines: frame, X: x, Y: y}
}

func (v *View) page(palette style.Palette, text int) ([]string, string) {
	if v.input != nil {
		return []string{
			palette.Fg(style.Primary, "> ") + v.input.String() + palette.Fg(style.Primary, "▏"),
			"",
			palette.Fg(style.FgMostSubtle, "Enter saves the new objective; esc cancels."),
		}, "Edit goal"
	}

	if !v.Data.Shown() {
		return dialog.Wrap(palette, style.FgMostSubtle, "No goal set. Use /goal <objective> to start one.", text),
			"Goal"
	}

	status := v.Data.Status
	if v.Data.StopReason != "" {
		status += " " + style.DetailSeparator + " " + v.Data.StopReason
	}

	lines := []string{
		dialog.KeyValue(palette, "Status", status, keyWidth),
		dialog.KeyValue(palette, "Turns", fmt.Sprintf("%d/%d", v.Data.Turns, v.Data.MaxTurns), keyWidth),
		dialog.KeyValue(palette, "Tokens", fmt.Sprintf("%d/%d", v.Data.Tokens, v.Data.MaxTokens), keyWidth),
		"",
		dialog.SectionHeader(palette, "Objective", text),
	}
	lines = append(lines, dialog.Wrap(palette, style.FgBase, v.Data.Text, text)...)

	if v.Data.Reason != "" {
		lines = append(lines, "", dialog.KeyValue(palette, "Reason",
			dialog.Cut(v.Data.Reason, text-keyWidth-1), keyWidth))
	}

	return lines, "Goal"
}

func (v *View) titleInfo(palette style.Palette) string {
	if v.input != nil || !v.Data.Shown() {
		return ""
	}

	return " " + palette.Fg(style.FgMostSubtle, v.Data.Status)
}

func (v *View) hints() []dialog.Hint {
	if v.input != nil {
		return []dialog.Hint{{Key: dialog.KeyEnter, Desc: "save"}, {Key: "esc", Desc: "cancel"}}
	}

	toggle := "resume"
	if v.Data.Status == "active" {
		toggle = "pause"
	}

	return []dialog.Hint{
		{Key: "p", Desc: toggle},
		{Key: "c", Desc: "clear"},
		{Key: "e", Desc: "edit"},
		dialog.HintClose,
	}
}
