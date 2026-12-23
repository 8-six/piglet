package frontend

import (
	"slices"
	"testing"
	"time"

	"github.com/8-six/piglin/frontend/modelpicker"
)

const ctrlN = "\x0e"

func TestProvidersKey_OpensConnectsAndGoesBack(t *testing.T) {
	s, h := testSession(t)
	withEditor(s, "")
	withModels(s)
	s.openChooser(modelpicker.PickModel)
	s.chooserInput(ctrlN)

	if s.choose.kind != providerPick || len(s.chooserBlock().Lines) == 0 {
		t.Fatalf("ctrl+n shows %q", s.choose.kind)
	}

	s.chooserInput("\x1b")

	if !s.choose.open || s.choose.kind != modelpicker.PickModel {
		t.Fatal("esc did not go back to the models")
	}

	s.chooserInput(ctrlN)
	s.chooserInput("\r")

	if s.choose.open {
		t.Error("the overlay stays open")
	}

	waitLocked(t, s, func() bool { return slices.Equal(h.sent, []string{"/provider login"}) })
}

// waitLocked waits until what another goroutine changes holds.
func waitLocked(t *testing.T, s *session, done func() bool) {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		s.mu.Lock()
		ok := done()
		s.mu.Unlock()

		if ok {
			return
		}
	}

	t.Fatal("it did not happen")
}

func TestSendProvider_HoldsTheCommandWhilePiGIsBusy(t *testing.T) {
	s, _ := testSession(t)
	withModels(s)
	s.openChooser(modelpicker.PickModel)
	s.choose.native = "n"
	s.turnChooser(providerPick)
	s.chooserInput("disc")
	s.applyChoice(s.entries())

	waitLocked(t, s, func() bool { return s.held.text == "/provider logout" })
}

func TestProvidersRow_OpensWithoutModels(t *testing.T) {
	s, _ := testSession(t)
	s.live.state.Models = &modelpicker.List{}
	s.openChooser(modelpicker.PickModel)

	if got := s.entries(); !s.choose.open || len(got) != 1 {
		t.Fatalf("entries = %+v", got)
	}

	if !s.chooserClick("0", 1) || s.choose.kind != providerPick {
		t.Errorf("a click shows %q", s.choose.kind)
	}
}
