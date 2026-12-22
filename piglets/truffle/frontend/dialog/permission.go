package dialog

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

// ItemID is the mouse target of the item at that index of a [Pane]'s page, "" for a line that holds none.
func ItemID(item int) string {
	if item < 0 {
		return ""
	}

	return strconv.Itoa(item)
}

// permissionTitle is the selector title the pig-durable gate asks with, "Allow bash? git push (rule bash git *)".
var permissionTitle = regexp.MustCompile(`(?s)^Allow (\S+)\? (.*) \(rule (.*)\)$`)

// mixChoices are the permission gate's choices as Claude Code words them.
//
//nolint:gochecknoglobals // fixed labels
var mixChoices = map[string]string{
	"Allow":                  "Yes",
	"Allow for this session": "Yes, and don't ask again this session",
	"Deny":                   "No",
	"Deny with a reason":     "No, and tell the agent what to do instead",
}

// maxNumbered is the most choices a numbered selector has: one digit key each.
const maxNumbered = 9

// Numbered reports whether the selector's choices are numbered and answered with a digit key, as Claude Code's
// prompts are, for a short list with no filter.
func Numbered(sel fe.Selector) bool {
	return !sel.Searchable && sel.Confirm == "" && len(sel.Tabs) < minTabs &&
		len(sel.Items) > 1 && len(sel.Items) <= maxNumbered
}

// mixPermission is the permission prompt as Claude Code draws it: the kind of call as the title, what it runs and the
// rule that asked under it, then "Do you want to proceed?" over the numbered choices.
func mixPermission(palette style.Palette, p picker, tool, subject, rule string) picker {
	p.title = permissionKind(tool)
	p.heading = append([]string{
		"  " + palette.Fg(style.FgBase, strings.ReplaceAll(callSubject(tool, subject), "\n", "^J")),
		"  " + palette.Fg(style.FgSubtle, "rule "+rule),
		"",
		" " + palette.Fg(style.FgBase, "Do you want to proceed?"),
	}, p.heading...)
	p.hints = []Hint{{"1-" + strconv.Itoa(len(p.rows)), hintAnswer}, HintChoose, {KeyEnter, hintSelect}, {keyEsc, "no"}}

	return p
}

// permissionKind is the prompt's title for a tool: "Bash command", "Edit file", or "Agent call" for any other.
func permissionKind(tool string) string {
	switch tool {
	case toolBash:
		return "Bash command"
	case "edit", "multiedit":
		return "Edit file"
	case "write":
		return "Write file"
	case "read":
		return "Read file"
	default:
		return strings.ToUpper(tool[:1]) + tool[1:] + " call"
	}
}

// permission redraws an approval selector of pig-durable' permission gate as Crush's permission dialog: a "Permission
// Required" title and the tool, subject and rule as labelled rows above the choices.
func permission(palette style.Palette, p picker) picker {
	m := permissionTitle.FindStringSubmatch(p.title)
	if m == nil {
		return p
	}

	return mixPermission(palette, p, m[1], m[2], m[3])
}

// mixFrame is a dialog's frame: rounded sides in the separator colour like the composer's box, the title and
// its meta in the top border and, under a title, a blank row.
func mixFrame(palette style.Palette, f Frame, body []string, inner int) []string {
	edge := func(s string) string { return palette.Fg(style.Separator, s) }

	meta := cmp.Or(f.Meta, f.TitleInfo)
	token := cmp.Or(f.TitleToken, style.Primary)
	top := edge(style.FrameTopLeft + style.FrameHorizontal)

	used := 1

	if f.Title != "" {
		title := " " + ansi.Truncate(f.Title, max(0, inner-4), style.Ellipsis) + " " //nolint:mnd // room for the ends
		top += palette.Bold(token, title)
		used += ansi.StringWidth(title)
	}

	tail := ""
	if meta != "" && used+ansi.StringWidth(meta)+3 <= inner {
		tail = " " + meta + " " + edge(style.FrameHorizontal)
	}

	top += edge(strings.Repeat(style.FrameHorizontal, max(0, inner-used-ansi.StringWidth(tail)))) + tail +
		edge(style.FrameTopRight)

	out := make([]string, 0, len(body)+3) //nolint:mnd // the borders and the blank row
	out = append(out, top)

	if f.Title != "" { // the blank row a titled frame keeps under its title, as FrameTop counts
		out = append(out, edge(style.FrameVertical)+strings.Repeat(" ", inner)+edge(style.FrameVertical))
	}

	for _, row := range body {
		out = append(out, edge(style.FrameVertical)+PadTo(row, inner)+edge(style.FrameVertical))
	}

	return append(out, edge(style.FrameBottomLeft+strings.Repeat(style.FrameHorizontal, inner)+style.FrameBottomRight))
}
