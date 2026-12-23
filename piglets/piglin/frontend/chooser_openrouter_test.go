package frontend

import (
	"slices"
	"strings"
	"testing"

	"github.com/8-six/piglin/frontend/modelpicker"
)

const ctrlO = "\x0f"

func TestRoutingKey_OpensTheProvidersOfAnOpenRouterModel(t *testing.T) {
	s, h := testSession(t)
	withEditor(s, "")
	s.live.state.Models = &modelpicker.List{Current: "openrouter/a/b", Available: []modelpicker.Model{
		{Provider: "openrouter", ID: "a/b"},
	}}
	s.openChooser(modelpicker.PickModel)

	if !strings.Contains(strings.Join(s.chooserBlock().Lines, "\n"), "ctrl+o") {
		t.Error("the footer does not have the key")
	}

	s.chooserInput(ctrlO)
	waitLocked(t, s, func() bool { return slices.Equal(h.sent, []string{"/openrouter model a/b"}) })
}

func TestRoutingKey_IsNotForOtherModels(t *testing.T) {
	s, _ := testSession(t)
	withModels(s)
	s.openChooser(modelpicker.PickModel)

	if strings.Contains(strings.Join(s.chooserBlock().Lines, "\n"), "ctrl+o") {
		t.Error("the footer has the key")
	}

	s.chooserInput(ctrlO)

	if !s.choose.open {
		t.Error("the overlay closed")
	}
}
