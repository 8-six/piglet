package dialog

// A question the agent waits on, drawn in the composer's place as Claude Code draws its permission prompt: the box
// keeps its borders, the kind of call is the title on its top border, the rows are the question and its numbered
// choices, and the keys go to the row under the box.

import (
	"regexp"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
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
}

// Ask is the call a permission prompt asks about: the tool and what it acts on.
type Ask struct {
	Tool, Subject string
}

// ParseAsk reads the call from the title of pig-durable' permission selector, "Allow bash? git push (rule bash git *)".
func ParseAsk(title string) (Ask, bool) {
	m := permissionTitle.FindStringSubmatch(title)
	if m == nil {
		return Ask{}, false
	}

	return Ask{Tool: m[1], Subject: callSubject(m[1], strings.ReplaceAll(m[2], "\n", "^J"))}, true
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

// IsPermission reports whether sel is pig-durable' permission prompt, which the box layout draws in the composer's
// place.
func IsPermission(sel fe.Selector) bool {
	return sel.Confirm == "" && permissionTitle.MatchString(sel.Title)
}

// reasonTitle is the question pig-durable asks after "No, and tell the agent what to do instead".
var reasonTitle = regexp.MustCompile(`^\s*Why deny this (\S+) call\?\s*$`)

// ReasonField reads the reason dialog out of the dock's lines, as PiG draws it when no frontend node stands for it:
// the tool it asks about and the text typed so far on its "> " row.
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

		named := "Yes, and don't ask again for " + ask.Subject + " this session"
		if ask.Subject != "" && ansi.StringWidth(ask.Subject) <= maxNamed && ansi.StringWidth(named) <= width-choiceLead {
			return named
		}

		general := "Yes, and don't ask again for " + what + " this session"
		if ansi.StringWidth(general) <= width-choiceLead {
			return general
		}

		return "Yes, and don't ask again this session"
	case "Deny":
		return "No"
	case "Deny with a reason":
		return "No, and tell the agent what to do instead"
	default:
		return label
	}
}

// maxNamed is the widest subject the second choice names; a longer one, or one the row has no room for, reads as
// "this command".
const maxNamed = 40

// choiceLead is the cells before a choice's text: "→ 4. ".
const choiceLead = 5

// PermissionPrompt draws pig-durable' permission selector for the composer's place, width cells wide: what the call
// runs in code style, then "Do you want to proceed?" over the numbered choices, the cursor's row marked with →.
func PermissionPrompt(palette style.Palette, id string, sel fe.Selector, width int, hover string) Waiting {
	ask, _ := ParseAsk(sel.Title)
	rows := []string{ //nolint:prealloc // a few rows, appended in turn
		subjectRow(palette, ask, width), "",
		palette.Fg(style.FgBase, "Do you want to proceed?"),
	}

	list := make([]Row, 0, len(sel.Items))
	ids := make([]string, 0, len(sel.Items))

	for i, item := range sel.Items {
		label := strconv.Itoa(i+1) + ". " + permissionChoices(ask, item.Label, width)
		list = append(list, Row{Title: label, Hover: hover != "" && hover == item.ID})
		ids = append(ids, item.ID)
	}

	selected := -1

	for i, item := range sel.Items {
		if item.ID == sel.Selected {
			selected = i
		}
	}

	top := len(rows)
	rows = append(rows, choiceRows(palette, list, selected, width)...)

	return Waiting{
		Title: permissionKind(ask.Tool), Rows: rows, Node: id, Ask: ask,
		Hints: []Hint{{"1-" + strconv.Itoa(len(list)), hintAnswer}, HintChoose, {KeyEnter, hintSelect}, {keyEsc, "no"}},
		List:  &ListHit{Node: id, Top: top, Items: ids, Selected: selected, Rows: ids},
	}
}

// ReasonPrompt is the same prompt once "No, and tell the agent what to do instead" is chosen: that choice stays marked
// and a text field under it takes what the agent should do instead.
func ReasonPrompt(palette style.Palette, ask Ask, field Input, width int) Waiting {
	rows := []string{ //nolint:prealloc // a few rows, appended in turn
		subjectRow(palette, ask, width), "",
		palette.Fg(style.FgBase, "Do you want to proceed?"),
	}

	list := []Row{
		{Title: "1. " + permissionChoices(ask, "Allow", width)},
		{Title: "2. " + permissionChoices(ask, "Allow for this session", width)},
		{Title: "3. " + permissionChoices(ask, "Deny", width)},
		{Title: "4. " + permissionChoices(ask, "Deny with a reason", width)},
	}
	rows = append(rows, choiceRows(palette.Recede(), list, len(list)-1, width)...)

	indent := "     " // under the choice's text, past "→ 4. "
	prompt := palette.Fg(style.Primary, ">") + " "

	text := field.view(palette, max(1, width-ansi.StringWidth(indent)-2)) //nolint:mnd // "> "
	if field.Text == "" {
		text = style.Reverse(" ") + palette.Fg(style.FgMostSubtle, "Tell the agent what to do instead")
	}

	rows = append(rows, indent+prompt+text)

	return Waiting{
		Title: permissionKind(ask.Tool), Rows: rows, Ask: ask, Field: true,
		Hints: []Hint{{KeyEnter, "send"}, {keyEsc, "cancel"}},
	}
}

// subjectRow is what the call acts on, in the code style of the chat's inline code: "$ git push origin main" for a
// command, the path for a file.
func subjectRow(palette style.Palette, ask Ask, width int) string {
	text := ask.Subject
	if ask.Tool == toolBash {
		text = "$ " + text
	}

	text = ansi.Truncate(text, max(1, width-2), style.Ellipsis) //nolint:mnd // the code padding

	return palette.Fill(style.BgLeastVisible, style.Secondary, " "+text+" ")
}

// choiceRows are the choices as a list draws them, without the list's lead cell, so the cursor's band starts at the
// text column and ends where the text may end, as on the work pages.
func choiceRows(palette style.Palette, list []Row, selected, width int) []string {
	rows := List(palette, list, selected, 0, len(list), width+1)
	for i, row := range rows {
		rows[i] = ansi.TruncateLeft(row, 1, "")
	}

	return rows
}
