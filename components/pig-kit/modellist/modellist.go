// Package modellist lets piglin's frontend ask piglin-core for the list of models. PiG hands out its whole catalog to
// answer, so the list is read only when a screen needs it. Both sides run in one process.
package modellist

import "sync"

// shared is the state of the one frontend and the one extension of the process.
//
//nolint:gochecknoglobals // the two sides share nothing else
var shared struct {
	mu       sync.Mutex
	followed bool
	asked    bool // before anyone served
	read     func()
}

// Follow says that this process has a frontend that asks for the list.
func Follow() {
	shared.mu.Lock()
	defer shared.mu.Unlock()

	shared.followed = true
}

// Followed reports whether someone asks for the list; without it the extension has to read the list unasked.
func Followed() bool {
	shared.mu.Lock()
	defer shared.mu.Unlock()

	return shared.followed
}

// Ask has the list read, now or as soon as it is served.
func Ask() {
	shared.mu.Lock()
	read := shared.read
	shared.asked = read == nil
	shared.mu.Unlock()

	if read != nil {
		read()
	}
}

// Serve makes read the function that answers. It must not block.
func Serve(read func()) {
	shared.mu.Lock()
	asked := shared.asked
	shared.asked, shared.read = false, read
	shared.mu.Unlock()

	if asked {
		read()
	}
}
