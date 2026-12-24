package frontend

import (
	"slices"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestQuitKey_AsksOnceWhileJobsRun(t *testing.T) {
	s, _ := testSession(t)
	ed := fe.Editor{}

	if s.quitKey("\x04", ed) {
		t.Error("asked with nothing running")
	}

	s.foot = fe.Footer{ExtensionStatuses: []string{"bg: 2 jobs · make, go test"}}

	if s.liveWork() != "2 jobs" {
		t.Fatalf("work = %q", s.liveWork())
	}

	if s.quitKey("\x04", fe.Editor{Text: "x"}) || s.quitKey("\x03", fe.Editor{Text: "x"}) || s.quitKey("x", ed) {
		t.Error("took a key that does not quit")
	}

	if !s.quitKey("\x04", ed) || lastToast(s).text != "ctrl+d again quits and stops 2 jobs" {
		t.Errorf("toast = %q", lastToast(s).text)
	}

	if s.quitKey("\x04", ed) {
		t.Error("the second ctrl+d was held back")
	}

	s.quitAsked = time.Now().Add(-2 * quitWindow)

	if !s.quitKey("\x04", ed) {
		t.Error("an old question still counts")
	}
}

func TestQuitKey_TheSecondCtrlCQuits(t *testing.T) {
	s, h := testSession(t)
	withEditor(s, "")
	s.foot = fe.Footer{ExtensionStatuses: []string{"bg: 1 job · make"}}

	if !s.quitKey("\x03", fe.Editor{}) || lastToast(s).text != "ctrl+c again quits and stops 1 job" || len(h.sent) != 0 {
		t.Errorf("toast = %q, sent = %q", lastToast(s).text, h.sent)
	}

	if !s.quitKey("\x03", fe.Editor{}) || !slices.Equal(h.sent, []string{quitCommand}) {
		t.Errorf("sent = %q", h.sent)
	}
}

func TestAsksToQuit_OnlyBeforeItStopsWork(t *testing.T) {
	s, _ := testSession(t)
	if s.asksToQuit("quit") {
		t.Error("asked with nothing running")
	}

	s.foot = fe.Footer{ExtensionStatuses: []string{"bg: 1 job · make"}}

	if s.asksToQuit("model") {
		t.Error("asked for a command that does not quit")
	}

	if !s.asksToQuit("quit") || lastToast(s).text != "enter again quits and stops 1 job" {
		t.Errorf("toast = %q", lastToast(s).text)
	}

	if s.asksToQuit("quit") {
		t.Error("the second enter was held back")
	}
}
