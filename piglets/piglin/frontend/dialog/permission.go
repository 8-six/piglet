package dialog

import (
	"regexp"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

// ItemID is the mouse target of the item at that index of a [Pane]'s page, "" for a line that holds none.
func ItemID(item int) string {
	if item < 0 {
		return ""
	}

	return strconv.Itoa(item)
}

// permissionTitle is the first line of the title pig-durable's gate asks: "Allow bash? git push (rule bash git *)".
var permissionTitle = regexp.MustCompile(`^Allow (\S+)\? (.*) \(rule (.*)\)$`)

// maxNumbered is the most choices a numbered selector has: one digit key each.
const maxNumbered = 9

// Numbered reports a short unfiltered list answered with digits.
func Numbered(sel fe.Selector) bool {
	return !sel.Searchable && sel.Confirm == "" && len(sel.Tabs) < minTabs &&
		len(sel.Items) > 1 && len(sel.Items) <= maxNumbered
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
