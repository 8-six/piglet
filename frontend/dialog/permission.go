package dialog

import (
	"regexp"
	"strings"

	"github.com/8-six/pig-crush/frontend/style"
)

// permissionTitle is the selector title crush's permission gate asks with, "Allow bash? git push (rule bash git *)".
var permissionTitle = regexp.MustCompile(`(?s)^Allow (\S+)\? (.*) \(rule (.*)\)$`)

// permission redraws an approval selector of crush's permission gate as Crush's permission dialog: a "Permission
// Required" title and the tool, subject and rule as labelled rows above the choices. Any other selector is returned
// unchanged.
func permission(palette style.Palette, p picker) picker {
	m := permissionTitle.FindStringSubmatch(p.title)
	if m == nil {
		return p
	}

	label := func(name, value string) string { // a newline would break the row; it shows as ^J, as the gate writes it
		return " " + palette.Fg(style.FgSubtle, name) + "  " + palette.Fg(style.FgBase, strings.ReplaceAll(value, "\n", "^J"))
	}

	p.title = "Permission Required"
	p.heading = append([]string{label("Tool   ", m[1]), label("Subject", m[2]), label("Rule   ", m[3]), ""}, p.heading...)
	p.hints = []Hint{HintChoose, {KeyEnter, "answer"}, {keyEsc, "deny"}}

	return p
}
