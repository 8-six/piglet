// Package livestate hands what piglin-core knows about a session to piglin's frontend. Both sides run in one process.
package livestate

import "sync"

// Follow says that this process has a frontend that reads the states, and has wake called after each Publish. The
// publisher may hold locks of its own, so wake must not block, paint or call the publisher.
func Follow(wake func()) {
	shared.mu.Lock()
	defer shared.mu.Unlock()

	shared.wake = wake
}

// Followed reports whether someone reads the states; without it there is nothing to publish for.
func Followed() bool {
	shared.mu.Lock()
	defer shared.mu.Unlock()

	return shared.wake != nil
}

// Publish makes body the state of the session, with the long texts it names by id. The package keeps both: the caller
// must not change them afterwards.
func Publish(session string, body []byte, texts map[string]string) {
	shared.mu.Lock()

	if shared.states == nil {
		shared.states = map[string]state{}
	}

	shared.version++
	shared.states[session] = state{body: body, texts: texts, version: shared.version}
	wake := shared.wake
	shared.mu.Unlock()

	if wake != nil {
		wake()
	}
}

// Read is the last state of the session and its version, which no other state shares; nil and 0 without one. The
// caller must not change body.
func Read(session string) (body []byte, version uint64) {
	shared.mu.Lock()
	defer shared.mu.Unlock()

	s := shared.states[session]

	return s.body, s.version
}

// Text is a text of the session's last state, and whether that state has it.
func Text(session, id string) (string, bool) {
	shared.mu.Lock()
	defer shared.mu.Unlock()

	text, ok := shared.states[session].texts[id]

	return text, ok
}

// Drop forgets the state of a session that ended. It wakes nobody, as the next session's state follows.
func Drop(session string) {
	shared.mu.Lock()
	defer shared.mu.Unlock()

	delete(shared.states, session)
}

// shared holds the states of the process, by session file.
//
//nolint:gochecknoglobals // the two sides share nothing else
var shared struct {
	mu      sync.Mutex
	wake    func()
	states  map[string]state
	version uint64 // of the last Publish
}

type state struct {
	body    []byte
	texts   map[string]string
	version uint64
}
