// Package rowtext lays out the rows of a report screen as plain text: colouring with theme tokens, rules, right-aligned
// pairs, wrapped lines and the short forms of counts and ages Crush uses.
package rowtext

// Paint colours text with a theme token; the nil Paint leaves text plain, as when there is no UI to draw on.
type Paint func(token, text string) string

// Do colours text with token, or returns it as it is for a nil Paint.
func (p Paint) Do(token, text string) string {
	if p == nil {
		return text
	}

	return p(token, text)
}

// Theme tokens of PiG's theme the screens paint with.
const (
	TokenMuted   = "muted"
	TokenDim     = "dim"
	TokenText    = "text"
	TokenAccent  = "accent"
	TokenSuccess = "success"
	TokenBorder  = "borderMuted"
	TokenError   = "error"
	TokenWarning = "warning"
)
