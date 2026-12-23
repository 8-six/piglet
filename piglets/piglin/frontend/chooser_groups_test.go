package frontend

import (
	"os"
	"slices"
	"testing"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/modelpicker"
	"github.com/8-six/piglin/frontend/settings"
)

func twoProviders(s *session) {
	s.live.state.Models = &modelpicker.List{Current: "p/b", Available: []modelpicker.Model{
		{Provider: "o", ID: "z"}, {Provider: "p", ID: "a"}, {Provider: "p", ID: "b"},
	}}
}

func TestFoldKey_ClosesAndOpensAProvider(t *testing.T) {
	s, _ := testSession(t)
	twoProviders(s)
	s.openChooser(modelpicker.PickModel)

	open := len(s.entries())
	s.chooserInput("\x1b[D")

	picked := s.entries()[s.choose.selected]
	if len(s.entries()) != open-2 || picked.Title != "p" || picked.Fold != dialog.FoldClosed || !picked.Current ||
		picked.Info != "2" {
		t.Fatalf("left picked %+v of %d rows", picked, len(s.entries()))
	}

	saved := settings.Load(s.live.settingsPath(os.Getenv)).ClosedProviders
	if !slices.Equal(saved, []string{"p"}) {
		t.Errorf("saved = %q", saved)
	}

	s.openChooser(modelpicker.PickModel)

	if s.entries()[s.choose.selected].Title != "p" {
		t.Error("the overlay did not open on the closed provider of the current model")
	}

	s.chooserInput("\x1b[D") // already closed

	for _, open := range []string{"\x1b[C", "\r"} {
		s.chooserInput(open)

		if got := s.entries()[s.choose.selected]; got.Value != "p/a" {
			t.Errorf("%q picked %+v", open, got)
		}

		s.chooserInput("\x1b[D")
	}

	s.choose.filter.Text = []rune("a")
	if got := s.entries(); len(got) != 2 || got[1].Value != "p/a" {
		t.Errorf("a closed provider hides a match: %+v", got)
	}
}

func TestChooserClick_FoldsTheProvider(t *testing.T) {
	s, _ := testSession(t)
	twoProviders(s)
	s.openChooser(modelpicker.PickModel)

	if !s.chooserClick("0", 1) || s.entries()[0].Fold != dialog.FoldClosed || s.choose.selected != 0 {
		t.Errorf("entries = %+v", s.entries())
	}
}

func TestGroupHeader_NoneAboveTheLastRow(t *testing.T) {
	entries := append(modelRows([]modelpicker.Entry{{Value: "a", Detail: "p"}}, nil), providersRow())
	if groupHeader(entries, 1) != 0 || groupHeader(entries, 2) != -1 {
		t.Error("the providers row belongs to a provider")
	}
}
