package frontend

import (
	"slices"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/layout"
)

func editorNode(dock nodes) (fe.Editor, bool) {
	for _, e := range dock {
		if ed, ok := e.node.(fe.Editor); ok {
			return ed, true
		}
	}

	return fe.Editor{}, false
}

func isWorking(dock nodes) bool {
	return slices.ContainsFunc(dock, func(e entry) bool {
		_, ok := e.node.(fe.Working)

		return ok
	})
}

func (s *session) editorState() editor.State {
	if isWorking(s.dock) {
		return editor.Working
	}

	if ed, ok := editorNode(s.dock); ok && ed.Text != "" {
		return editor.Drafting
	}

	return editor.Ready
}

// dockView lays the dock's nodes out top to bottom in width cells. Lines after the editor are PiG's autocomplete list:
// they come back apart as popup, to be drawn over the chat above the editor.
func (s *session) dockView(width int) (rows, popup []string) {
	state := s.editorState()
	seenEditor := false

	for _, e := range s.dock {
		switch n := e.node.(type) {
		case fe.Editor:
			from, to := s.sel.span(n.Text)
			s.editorRow = len(rows)
			opt := editor.Options{From: from, To: to, Blocks: s.live.cfg.ImageChips(), Hover: s.mouse.hoverBlock - 1}
			rows = append(rows, editor.ViewWith(s.palette, n, width, s.pick, state, opt)...)
			seenEditor = true
		case fe.Lines:
			if seenEditor {
				popup = append(popup, n.Lines...)
			} else {
				rows = append(rows, n.Lines...)
			}
		default:
		}
	}

	return rows, layout.ClipPopup(popup)
}

// dockedAnchor is the anchor of an extension overlay that takes the editor's place, as the ask dialog does, instead of
// floating over the chat. While one shows, the composer is hidden and every key goes to the overlay through PiG.
const dockedAnchor = "bottom-center"

// dockedOverlay is the overlay that replaces the editor, if one shows.
func (s *session) dockedOverlay() (fe.Overlay, bool) {
	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok && o.Anchor == dockedAnchor && !o.NonCapturing && !o.Fullscreen {
			return o, true
		}
	}

	return fe.Overlay{}, false
}
