package frontend

import (
	"slices"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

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
	ed, ok := editorNode(s.dock)
	hasText, working := ok && ed.Text != "", isWorking(s.dock)

	switch {
	case working && hasText:
		return editor.WorkingDrafting
	case working:
		return editor.Working
	case hasText:
		return editor.Drafting
	default:
		return editor.Ready
	}
}

// capturingOverlay reports whether an extension overlay takes the keys from the dock. PiG then sends the whole dock
// render, its footer lines included, as one Lines node in place of the editor and footer nodes.
func (s *session) capturingOverlay() bool {
	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok && !o.NonCapturing {
			return true
		}
	}

	return false
}

// dockView lays the dock's nodes out top to bottom in width cells. Lines after the editor are PiG's autocomplete list:
// they come back apart as popup, to be drawn over the chat above the editor. While a capturing overlay shows, PiG's
// Lines node is the whole dock with its footer and is not drawn as the dock.
func (s *session) dockView(width int) (rows, popup []string) {
	state := s.editorState()
	capturing := s.capturingOverlay()
	seenEditor := false

	for _, e := range s.dock {
		switch n := e.node.(type) {
		case fe.Editor:
			from, to := s.sel.span(n.Text)
			s.editorRow = len(rows)
			opt := editor.Options{
				From: from, To: to, Blocks: s.live.cfg.ImageChips(), Hover: s.mouse.hoverBlock - 1,
				Starting: !n.Sendable && n.Text == "",
			}
			rows = append(rows, editor.ViewWith(s.palette, n, width, s.pick, state, opt)...)
			seenEditor = true
		case fe.Lines:
			if capturing {
				continue
			}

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
