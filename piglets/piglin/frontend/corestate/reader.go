package corestate

import (
	"encoding/json"
	"os"

	"github.com/8-six/piglin/extensions/pig-kit/livestate"

	"github.com/8-six/piglin/frontend/jsonfile"
)

// Reader decodes the live state of a session again only when it changed. The zero value is ready.
type Reader struct {
	fixture jsonfile.Reader[Live]
	live    Live
}

// Read returns the state of the session, the zero Live without one, and whether it changed since the last call.
func (r *Reader) Read(session string) (Live, bool) {
	if path := os.Getenv(FixtureEnv); path != "" {
		return r.fixture.Read(path)
	}

	body, version := livestate.Read(session)
	if version == r.live.UpdatedAt { // two sessions never share a version
		return r.live, false
	}

	r.live = Live{}
	if body != nil {
		_ = json.Unmarshal(body, &r.live) // what does not decode keeps its zero value
	}

	r.live.UpdatedAt = version

	return r.live, true
}

// Text is a text the session's state names by id, and whether there is one. In a fixture the id is a file.
func Text(session, id string) (string, bool) {
	if os.Getenv(FixtureEnv) == "" {
		return livestate.Text(session, id)
	}

	text, err := os.ReadFile(id) //nolint:gosec // a test's own file

	return string(text), err == nil
}

// Follow has wake called after each new state; see [livestate.Follow]. A fixture has no publisher to follow.
func Follow(wake func()) {
	if os.Getenv(FixtureEnv) == "" {
		livestate.Follow(wake)
	}
}

// FixtureEnv names a file that tests write in place of what piglin-core publishes.
const FixtureEnv = "PIGLIN_LIVE_FILE"
