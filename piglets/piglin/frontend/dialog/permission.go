package dialog

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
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

// The permission choices, as Claude Code words them.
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

// Numbered reports a short unfiltered list answered with digits.
func Numbered(sel fe.Selector) bool {
	return !sel.Searchable && sel.Confirm == "" && len(sel.Tabs) < minTabs &&
		len(sel.Items) > 1 && len(sel.Items) <= maxNumbered
}

// mixPermission draws the permission prompt as Claude Code does.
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

// permission draws pig-durable's approval as Crush's permission dialog.
func permission(palette style.Palette, p picker) picker {
	m := permissionTitle.FindStringSubmatch(p.title)
	if m == nil {
		return p
	}

	return mixPermission(palette, p, m[1], m[2], m[3])
}

// mixFrame is a frame with the title in the top border.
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
