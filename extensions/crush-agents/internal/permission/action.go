// Package permission decides whether a tool call may run: allow, ask or deny, from ordered rules keyed by tool name
// and, for shell and file tools, by a glob over the command or path. The last matching rule wins.
package permission

import (
	"errors"
	"fmt"
)

// Action is a rule's verdict.
type Action string

const (
	// Allow runs the call.
	Allow Action = "allow"
	// Ask asks the user; with nobody to ask it denies.
	Ask Action = "ask"
	// Deny blocks the call.
	Deny Action = "deny"
)

// ParseAction reads an action name.
func ParseAction(s string) (Action, error) {
	switch Action(s) {
	case Allow, Ask, Deny:
		return Action(s), nil
	}

	return "", fmt.Errorf("%w %q (want allow, ask or deny)", errUnknownAction, s)
}

var errUnknownAction = errors.New("unknown permission action")

// Unattended is the action to apply where no one can answer: ask becomes deny.
func (a Action) Unattended() Action {
	if a == Ask {
		return Deny
	}

	return a
}
