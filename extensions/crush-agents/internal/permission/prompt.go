package permission

import "fmt"

// The choices of the permission prompt, in its order. Frontends that draw the prompt themselves (pig-crush) know it by
// its [Title] and these labels.
const (
	// AllowOnce lets the one pending call run.
	AllowOnce = "Allow"

	// AllowSession lets the call run and remembers the answer for the rest of the session.
	AllowSession = "Allow for this session"

	// DenyCall stops the pending call and tells the model it was refused.
	DenyCall = "Deny"
)

// Choices are the permission prompt's options.
//
//nolint:gochecknoglobals // Existing callers use this configurable list of prompt choices.
var Choices = []string{AllowOnce, AllowSession, DenyCall}

// Title is the permission prompt's one-line title: "Allow bash? git push (rule …)". Frontends find the tool after
// "Allow " and before "?".
func Title(tool, subject, rule string) string {
	return fmt.Sprintf("Allow %s? %s (rule %s)", tool, subject, rule)
}

// Grant is what a session remembers after "Allow for this session": the rule that asked, so a later call it matches is
// allowed without asking. A call that matched no rule never asks, so it has no grant.
func Grant(d Decision) string {
	if d.Rule == nil {
		return ""
	}

	return d.Rule.Tool + "\x00" + d.Rule.Pattern + "\x00" + d.Rule.Source
}
