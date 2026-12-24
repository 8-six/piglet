package frontend

import (
	"os"
	"slices"
	"testing"

	"github.com/8-six/piglin/frontend/modelpicker"
	"github.com/8-six/piglin/frontend/settings"
)

func TestChooserInput_FiltersMovesAndSends(t *testing.T) {
	s, h := testSession(t)
	withEditor(s, "")
	withModels(s)
	s.openChooser(modelpicker.PickModel)

	for _, input := range []string{"a", "\x1b[B", "\x1b[A"} {
		if !s.chooserInput(input) {
			t.Errorf("%q was not taken", input)
		}
	}

	if !s.chooserInput("\r") || s.choose.open || !slices.Equal(h.sent, []string{"/model p/a"}) {
		t.Errorf("sent = %q", h.sent)
	}
}

func TestChooserInput_PinsTheSelectedModel(t *testing.T) {
	s, _ := testSession(t)
	withModels(s)
	s.openChooser(modelpicker.PickModel)

	if !s.chooserInput("p") {
		t.Fatal("p was not taken")
	}

	got := settings.Load(s.live.settingsPath(os.Getenv)).PinnedModels
	if !slices.Equal(got, []string{"p/b"}) || s.entries()[s.choose.selected].Value != "p/b" {
		t.Errorf("pinned = %q", got)
	}

	if !s.chooserInput("\x1b") || s.choose.open {
		t.Error("esc did not close")
	}
}

func TestChooserClick_TwiceApplies(t *testing.T) {
	s, h := testSession(t)
	withEditor(s, "")
	withModels(s)
	s.openChooser(modelpicker.PickModel)

	if s.chooserClick("3", 1) || s.chooserClick("x", 1) || !s.chooserClick("1", 2) || len(h.sent) != 1 {
		t.Errorf("sent = %q", h.sent)
	}

	if firstChoice(nil) != -1 {
		t.Error("an empty list has a choice")
	}
}

func TestChooserInput_EscClearsTheFilterFirst(t *testing.T) {
	s, _ := testSession(t)
	withModels(s)
	s.openChooser(modelpicker.PickModel)
	s.chooserInput("a")

	if s.chooserInput("\x1b"); !s.choose.open || s.choose.filter.String() != "" {
		t.Errorf("open = %v, filter = %q", s.choose.open, s.choose.filter.String())
	}

	if s.chooserInput("\x1b"); s.choose.open {
		t.Error("the second esc did not close")
	}
}
