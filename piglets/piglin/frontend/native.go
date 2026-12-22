package frontend

import (
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/modelpicker"
)

// A selector has no kind, so its title identifies /model and /thinking.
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

// overlayOpen reports an overlay the frontend owns: a viewer or the model overlay.
func (s *session) overlayOpen() bool { return s.viewerOpen() || s.choose.open }

// adoptNative replaces PiG's model and thinking selectors with ours.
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

// hidesReport reports the extension overlay that our viewer stands in for.
func (s *session) hidesReport(id string) bool {
	if id == "" || s.reportOverlay != id || s.reportViewer == viewerNone {
		return false
	}

	return s.reportViewer == viewerWork || s.viewer == s.reportViewer
}
