package permission

import (
	"fmt"
	"strings"
)

// The choices of the permission prompt, in its order.
const (
	// AllowOnce lets the one pending call run.
	AllowOnce = "Allow"

	// AllowSession lets the call run and remembers the answer for the rest of the session.
	AllowSession = "Allow for this session"

	// DenyCall stops the pending call and tells the model it was refused.
	DenyCall = "Deny"

	// DenyReason asks why the call is denied and passes the reason to the model.
	DenyReason = "Deny with a reason"
)

// Choices are the permission prompt's options.
var Choices = []string{AllowOnce, AllowSession, DenyCall, DenyReason} //nolint:gochecknoglobals // fixed choices

// Title is the permission prompt's one-line title: "Allow bash? git push (rule bash git push *)".
func Title(tool, subject, rule string) string {
	if subject == "" {
		subject = "(no arguments)"
	}

	return fmt.Sprintf("Allow %s? %s (rule %s)", visible(tool), visible(subject), visible(rule))
}

// visible is s with every control character shown in caret notation ("^[" for ESC, "^J" for a newline, "^?" for
// DEL), so the text the model wrote cannot move the cursor, recolour or rewrite the approval dialog.
func visible(s string) string {
	var b strings.Builder

	for _, r := range s {
		switch {
		case r < firstPrintable:
			_, _ = b.WriteString("^" + string(r+caretOffset)) // writes to a [strings.Builder] cannot fail
		case r == del:
			_, _ = b.WriteString("^?") // writes to a [strings.Builder] cannot fail
		case r >= firstC1 && r < afterC1: // C1 controls, CSI among them
			_, _ = fmt.Fprintf(&b, "\\u%04x", r) // writes to a [strings.Builder] cannot fail
		default:
			_, _ = b.WriteRune(r) // writes to a [strings.Builder] cannot fail
		}
	}

	return b.String()
}

const (
	firstPrintable = 0x20
	caretOffset    = 0x40 // ^A is 0x01 + 0x40
	del            = 0x7f
	firstC1        = 0x80
	afterC1        = 0xa0
)
