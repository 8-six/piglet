package frontend

import (
	"slices"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestSendCommand_WaitsForTheReportScreenToClose(t *testing.T) {
	s, h := testSession(t)
	s.reportOverlay = "o"
	s.sendCommand("/sessions rename id name")
	s.sendHeld()

	if len(h.sent) != 0 || lastToast(s).text != "" {
		t.Fatalf("sent = %q, toast = %q", h.sent, lastToast(s).text)
	}

	withEditor(s, "")
	s.sendHeld()
	s.sendHeld()

	if !slices.Equal(h.sent, []string{"/sessions rename id name"}) {
		t.Errorf("sent = %q", h.sent)
	}
}

func TestSendHeld_SaysSoWhenPiGNeverTakesInput(t *testing.T) {
	s, h := testSession(t)
	s.held = heldCommand{text: "/new", until: time.Now().Add(-time.Second)}
	s.sendHeld()

	if len(h.sent) != 0 || s.held.text != "" || lastToast(s).level != fe.ToastError {
		t.Errorf("sent = %q, held = %q", h.sent, s.held.text)
	}
}
