package frontend

import (
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/modelpicker"
)

// The titles PiG gives the selectors that /model and /thinking open; a selector has no kind, so its title tells them
// apart.
const (
	nativeModelTitle    = "Select model"
	nativeThinkingTitle = "Thinking Level"
)

// nativeKind is the chooser kind that replaces PiG's selector n, or "" for any other selector.
func nativeKind(n fe.Selector) string {
	switch n.Title {
	case nativeModelTitle:
		return modelpicker.PickModel
	case nativeThinkingTitle:
		return modelpicker.PickThinking
	default:
		return ""
	}
}

// adoptNative swaps PiG's model or thinking selector for our overlay, so a bare /model or /thinking looks and behaves
// like the sidebar click and ctrl+l. PiG's selector stays open underneath, undrawn, and is driven with Env.Act: a
// choice is a Choose on it and closing is a Dismiss, which gives the editor its focus back. It runs on every frame.
func (s *session) adoptNative() {
	found := false

	for _, e := range s.dock {
		n, ok := e.node.(fe.Selector)
		if !ok || nativeKind(n) == "" {
			continue
		}

		found = true

		if s.skipNative == e.id || s.choose.open || s.viewerOpen() {
			continue
		}

		s.openChooser(nativeKind(n))

		if !s.choose.open {
			s.skipNative = e.id

			continue
		}

		s.choose.native = e.id
	}

	if found {
		return
	}

	s.skipNative, s.hideNative = "", ""

	if s.choose.native != "" {
		s.choose = chooser{}
	}
}

// drawsNative reports that our overlay stands in for the selector with this id, or has just dismissed it.
func (s *session) drawsNative(id string) bool { return s.choose.native == id || s.hideNative == id }

// dismissNative closes PiG's selector behind our overlay, if there is one.
func (s *session) dismissNative() {
	id := s.choose.native
	if id == "" || s.env.Act == nil {
		return
	}

	s.skipNative, s.hideNative = id, id
	s.act(fe.Action{Node: id, Kind: fe.Dismiss})
}
