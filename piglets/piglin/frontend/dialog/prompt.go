package dialog

// A permission question drawn in place of the composer.

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// The tool and the hint the permission prompts name.
const (
	toolBash   = "bash"
	hintAnswer = "answer"
	hintSelect = "select"
)

// Waiting is a question drawn in the composer's place.
type Waiting struct {
	Title string   // the kind of call, on the box's top border
	Rows  []string // the rows inside the box, each at most the width it was drawn for
	Hints []Hint   // the keys, for the row under the box
	List  *ListHit // the choices, for clicks; Top counts from the first of Rows
	Node  string   // the node the prompt answers
	Ask   Ask      // the call the prompt is about
	Field bool     // the prompt is typing a reason rather than choosing
	Body  Body     // the part of the call that shows
}

// Ask is the call a permission prompt asks about: the tool, what it acts on, and the change an edit or a write makes.
type Ask struct {
	Tool, Subject, Preview string
}

// View is where a prompt draws: the room it has and the first row of the call to show.
type View struct {
	Width, Rows, Top int
	Hover            string // the ID of the choice under the pointer
}

// ParseAsk reads the call from pig-durable's permission selector. Its title is "Allow bash? git push (rule bash git *)"
// and PiG gives the lines after it, the preview, as the description.
func ParseAsk(sel fe.Selector) (Ask, bool) {
	m := permissionTitle.FindStringSubmatch(sel.Title)
	if m == nil {
		return Ask{}, false
	}

	return Ask{Tool: m[1], Subject: callSubject(m[1], m[2]), Preview: sel.Description}, true
}

// noArguments is the subject pig-durable writes for a call it has nothing to show of.
const noArguments = "(no arguments)"

// callSubject is what a permission prompt names a call by: its subject, or the tool for a call with no arguments.
func callSubject(tool, subject string) string {
	if subject == noArguments {
		return tool
	}

	return subject
}

// IsPermission reports pig-durable's permission prompt.
func IsPermission(sel fe.Selector) bool {
	_, asks := ParseAsk(sel)

	return asks && sel.Confirm == ""
}

// reasonTitle is the question pig-durable asks after "No, and tell the agent what to do instead".
var reasonTitle = regexp.MustCompile(`^\s*Why deny this (\S+) call\?\s*$`)

// ReasonField reads the tool and typed text from PiG's reason dialog lines.
func ReasonField(lines []string) (tool, text string, ok bool) {
	for i, line := range lines {
		m := reasonTitle.FindStringSubmatch(ansi.Strip(line))
		if m == nil {
			continue
		}

		for _, row := range lines[i+1:] {
			plain := ansi.Strip(row)
			if rest, found := strings.CutPrefix(plain, "> "); found {
				return m[1], strings.TrimRight(rest, " "), true
			} else if plain == ">" {
				return m[1], "", true
			}
		}

		return m[1], "", true
	}

	return "", "", false
}

// permissionChoices are the gate's choices as Claude Code words them; the second names what it stops asking about.
func permissionChoices(ask Ask, label string, width int) string {
	switch label {
	case "Allow":
		return "Yes"
	case "Allow for this session": // the gate remembers the exact call, not the rule that asked
		what := "this command"
		if ask.Tool != toolBash {
			what = "this " + strings.ToLower(strings.TrimSuffix(permissionKind(ask.Tool), " call"))
		}

		general := "Yes, and don't ask again for " + what + " this session"
		if ask.Subject == "" || ansi.StringWidth(ask.Subject) > maxNamed {
			return firstFit(width, general, shortAllow, shorterAllow)
		}

		return firstFit(width, "Yes, and don't ask again for "+ask.Subject+" this session", general, shortAllow, shorterAllow)
	case "Deny":
		return "No"
	case "Deny with a reason":
		return firstFit(width, "No, and tell the agent what to do instead", "No, and tell the agent why")
	default:
		return label
	}
}

// The choice to allow a call for the session, where there is no room to name the call.
const (
	shortAllow   = "Yes, and don't ask again this session"
	shorterAllow = "Yes, for this session"
)

// firstFit is the first of texts that a choice of width cells shows whole, else the last.
func firstFit(width int, texts ...string) string {
	for _, text := range texts {
		if ansi.StringWidth(text) <= width-choiceLead-1 {
			return text
		}
	}

	return texts[len(texts)-1]
}

// maxNamed is the widest subject the second choice names.
const maxNamed = 40

// choiceLead is the cells before a choice's text: "▌ 4. ".
const choiceLead = 5

// PermissionPrompt draws the permission selector in place of the composer.
func PermissionPrompt(palette style.Palette, id string, sel fe.Selector, v View) Waiting {
	ask, _ := ParseAsk(sel)
	rows, body := ask.rows(palette, v, len(sel.Items))

	list := make([]Row, 0, len(sel.Items))
	ids := make([]string, 0, len(sel.Items))

	for i, item := range sel.Items {
		label := strconv.Itoa(i+1) + ". " + permissionChoices(ask, item.Label, v.Width)
		list = append(list, Row{Title: label, Hover: v.Hover != "" && v.Hover == item.ID})
		ids = append(ids, item.ID)
	}

	selected := -1

	for i, item := range sel.Items {
		if item.ID == sel.Selected {
			selected = i
		}
	}

	top := len(rows)
	rows = append(rows, choiceRows(palette, list, cursor{at: selected}, v.Width)...)

	hints := []Hint{{"1-" + strconv.Itoa(len(list)), hintAnswer}, HintChoose, {KeyEnter, hintSelect}, {keyEsc, "no"}}
	if body.Last > 0 {
		hints = slices.Insert(hints, 0, Hint{KeyPages, descScroll})
	}

	return Waiting{
		Title: permissionKind(ask.Tool), Rows: rows, Node: id, Ask: ask, Body: body, Hints: hints,
		List: &ListHit{Node: id, Top: top, Items: ids, Selected: selected, Rows: ids},
	}
}

// reasonRows are the four choices and the field.
const reasonRows = 5

// ReasonPrompt is the prompt after "No, and tell the agent what to do instead".
func ReasonPrompt(palette style.Palette, ask Ask, field Input, v View) Waiting {
	width := v.Width
	rows, body := ask.rows(palette, v, reasonRows)

	list := []Row{
		{Title: "1. " + permissionChoices(ask, "Allow", width)},
		{Title: "2. " + permissionChoices(ask, "Allow for this session", width)},
		{Title: "3. " + permissionChoices(ask, "Deny", width)},
		{Title: "4. " + permissionChoices(ask, "Deny with a reason", width)},
	}
	rows = append(rows, choiceRows(palette, list, cursor{at: len(list) - 1, away: true}, width)...)

	indent := "     " // under the choice's text, past "▌ 4. "
	prompt := palette.Fg(style.AccentText, icon.Prompt.String()) + " "

	text := field.view(palette, max(1, width-ansi.StringWidth(indent)-2)) //nolint:mnd // "› "
	if field.Text == "" {
		text = style.Reverse(" ") + palette.Fg(style.TextSubtle, "Tell the agent what to do instead")
	}

	rows = append(rows, indent+prompt+text)

	return Waiting{
		Title: permissionKind(ask.Tool), Rows: rows, Ask: ask, Field: true, Body: body,
		Hints: []Hint{{KeyEnter, "send"}, HintBack},
	}
}

// choiceRows draws the choices as list rows.
func choiceRows(palette style.Palette, choices []Row, sel cursor, width int) []string {
	return list(palette, choices, sel, 0, len(choices), width, false)
}
