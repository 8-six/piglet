// Package frontend is pig-crush's frontend member: the Crush layout PiG fuses into the Piglet Binary.
package frontend

import fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

type crush struct{}

// Frontend is the factory PiG calls.
func Frontend() fe.Frontend {
	return crush{}
}

// Open starts the Crush session on the alternate screen.
func (crush) Open(env fe.Env) (fe.Session, error) {
	return newSession(env), nil
}
