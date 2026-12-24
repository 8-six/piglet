package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/modelpicker"
)

func withModels(s *session) {
	s.live.state.Models = &modelpicker.List{Current: "p/b", Available: []modelpicker.Model{
		{Provider: "p", ID: "a"}, {Provider: "p", ID: "b"},
	}}
}

func TestOpenChooser_SelectsTheCurrentModel(t *testing.T) {
	s, _ := testSession(t)
	withModels(s)
	s.openChooser(modelpicker.PickModel)

	entries := s.entries()
	if !s.choose.open || !entries[0].Header || !entries[s.choose.selected].Current {
		t.Fatalf("chooser = %+v of %+v", s.choose, entries)
	}

	if len(s.chooserBlock().Lines) == 0 || !s.closeChooser() || s.closeChooser() {
		t.Error("the chooser did not draw and close once")
	}
}

func TestModelsRead_FillsTheOpenOverlay(t *testing.T) {
	s, _ := testSession(t)
	s.live.state.Models = &modelpicker.List{
		Current: "p/b", Partial: true, Available: []modelpicker.Model{{Provider: "p", ID: "b"}},
	}
	s.openChooser(modelpicker.PickModel)

	if !s.choose.reading || !strings.Contains(strings.Join(s.chooserBlock().Lines, "\n"), "Reading the models") {
		t.Errorf("chooser = %+v; want it to say that it reads the models", s.choose)
	}

	focus := s.focusedModel()

	s.modelsRead(focus)

	if !s.choose.reading {
		t.Error("the overlay took the partial list for the whole one")
	}

	withModels(s)
	s.modelsRead(focus)

	if got := s.entries()[s.choose.selected]; s.choose.reading || !got.Current {
		t.Errorf("selected = %+v; want the current model", got)
	}
}

func TestOpenChooser_WithNothingToListWarns(t *testing.T) {
	s, _ := testSession(t)
	s.openChooser(modePick)

	if s.choose.open || lastToast(s).level != fe.ToastError || lastToast(s).text == "" {
		t.Errorf("toast = %q", lastToast(s).text)
	}
}

func TestChooserRow_MarksPinsAndDefaults(t *testing.T) {
	pinned := modelpicker.Entry{Title: "m", Info: "id rest", Tag: modelpicker.PinnedTag, Current: true, Default: true}

	row := chooserRow(modelpicker.PickModel, pinned, "")
	if row.InfoTag != "default" || row.Pin == 0 || !row.Current || row.Info != pinned.Info {
		t.Errorf("row = %+v", row)
	}

	command := modelpicker.Entry{Detail: "d", Current: true}
	if row = chooserRow(palettePick, command, ""); row.Info != "d" || !row.Current {
		t.Errorf("command row = %+v", row)
	}
}

func TestOpenChooser_ReadsAListTheWatcherHasNotSeen(t *testing.T) {
	s, _ := testSession(t)
	writeLive(t, `{"models":{"available":[{"provider":"p","id":"a"}]}}`)

	s.openChooser(modelpicker.PickModel)

	if !s.choose.open {
		t.Error("the picker did not open on the models of the live state")
	}
}
