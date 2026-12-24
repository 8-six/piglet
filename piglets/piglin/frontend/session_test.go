package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/corestate"
)

// host records what a session asks PiG to do.
type host struct {
	out    strings.Builder
	sent   []string
	edits  []fe.Edit
	acts   []fe.Action
	clicks []fe.Click
	wheels []fe.Wheel
	undos  int
}

// testSession is a session without the goroutines of [newSession], with its own agent directory and no fixture.
func testSession(tb testing.TB) (*session, *host) {
	tb.Helper()

	dir := tb.TempDir()
	tb.Setenv("PIG_CODING_AGENT_DIR", dir)
	tb.Setenv(corestate.FixtureEnv, filepath.Join(dir, "live.json"))
	tb.Setenv("DISPLAY", "")
	tb.Setenv("WAYLAND_DISPLAY", "")

	h := &host{}
	s := &session{columns: 100, rows: 30, animDone: make(chan struct{}), liveWake: make(chan struct{}, 1)}
	s.env = fe.Env{
		Out:    &h.out,
		Getenv: os.Getenv,
		Send:   func(text string) { h.sent = append(h.sent, text) },
		Edit:   func(e fe.Edit) { h.edits = append(h.edits, e) },
		Act:    func(a fe.Action) { h.acts = append(h.acts, a) },
		Click:  func(c fe.Click) { h.clicks = append(h.clicks, c) },
		Wheel:  func(w fe.Wheel) { h.wheels = append(h.wheels, w) },
		Undo:   func() { h.undos++ },
	}

	tb.Cleanup(func() {
		icon.Use(icon.Unicode) // the settings of the session picked a set

		s.mu.Lock()
		defer s.mu.Unlock()

		s.closed = true

		s.dropToasts(func(*toast) bool { return true })
	})

	return s, h
}

// lastToast is the newest notice, an empty one when none shows.
func lastToast(s *session) toast {
	if len(s.toasts) == 0 {
		return toast{}
	}

	return *s.toasts[len(s.toasts)-1]
}

// withEditor docks an editor that takes input.
func withEditor(s *session, text string) {
	ed := fe.Editor{Text: text, Cursor: len(text), Sendable: true}
	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "editor", Node: ed})
}

func TestSession_PaintsUntilClosed(t *testing.T) {
	s, h := testSession(t)
	s.stopResize, s.stopLive = func() {}, func() {}

	err := s.Apply(fe.Frame{Ops: []fe.Op{
		{Kind: fe.Insert, Region: fe.RegionMain, ID: "a", Node: fe.MarkdownText{Role: fe.RoleUser, Text: "hello there"}},
		{Kind: fe.Insert, Region: fe.RegionDock, ID: "e", Node: fe.Editor{Sendable: true}},
	}})
	if err != nil || !strings.Contains(h.out.String(), "hello there") {
		t.Fatalf("apply: %v", err)
	}

	s.Suspend()
	h.out.Reset()

	err = s.paint()
	if err != nil || h.out.Len() != 0 {
		t.Error("a suspended session painted")
	}

	s.Resume()

	if !strings.HasPrefix(h.out.String(), enterScreen) {
		t.Error("resume did not take the screen back")
	}

	h.out.Reset()

	err = s.Close()
	if err != nil || h.out.String() != leaveScreen {
		t.Errorf("close wrote %q, %v", h.out.String(), err)
	}

	err = s.Close()
	if err != nil {
		t.Error(err)
	}
}
