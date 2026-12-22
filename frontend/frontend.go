// Package frontend is Truffle's frontend member: the Crush layout PiG fuses into the Piglet Binary.
package frontend

import (
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

type truffle struct{}

// Frontend is the factory PiG calls.
//
//nolint:ireturn // the SDK interface requires this return type
func Frontend() fe.Frontend {
	return truffle{}
}

// Open starts the Truffle session on the alternate screen.
//
//nolint:ireturn // the SDK interface requires this return type
func (truffle) Open(env fe.Env) (fe.Session, error) {
	return newSession(env), nil
}

const (
	defaultRows = 24 // until the terminal reports its size

	// A key PiG has not yet answered with a frame still counts as typed text: a "?" that follows it is text too.
	typedWindow = 300 * time.Millisecond

	// The kitty keyboard flag stack is per screen, so PiG's push on the main screen does not reach this alternate one.
	pushKeyboard = "\x1b[>7u"
	popKeyboard  = "\x1b[<u"

	enterScreen = "\x1b[?1049h\x1b[?25l\x1b[2J" + pushKeyboard + enableMouse
	leaveScreen = disableMouse + popKeyboard + "\x1b[?25h\x1b[?1049l"
)
