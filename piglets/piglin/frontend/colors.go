package frontend

import (
	"github.com/charmbracelet/colorprofile"

	"github.com/8-six/piglin/frontend/style"
)

// colors are the colours of the screen and what they were computed from.
type colors struct {
	request style.Request
	adopter style.Adopter // an extension's rows on the page
	raised  style.Adopter // and on an overlay
}

// recolor computes the colours again when the theme, the settings or the terminal's background changed. Nothing else
// does, as a frame has no time for it.
func (s *session) recolor() {
	if s.theme == nil {
		return // before PiG's first frame there is nothing to draw
	}

	request := style.Request{
		Theme: s.live.cfg.ThemeName(), Accent: s.live.cfg.Accent, Background: s.background, PiG: s.theme,
		Profile: colorprofile.TrueColor,
	}

	screen, limited := s.env.Out.(*style.Screen)
	if limited {
		request.Profile = screen.Profile()
	}

	if request == s.colors.request {
		return
	}

	set := style.Resolve(request)
	s.palette, s.raised = set.Page, set.Raised
	s.colors = colors{
		request: request, adopter: style.NewAdopter(s.theme, set.Page), raised: style.NewAdopter(s.theme, set.Raised),
	}
	s.chat.SetColors(s.palette, s.colors.adopter)

	if limited {
		screen.Limit(set.Profile)
	}

	s.painted = nil // the same rows may now mean other colours
}

// backgroundReply takes the terminal's answer to PiG's question about its background, and reports whether input is one.
// PiG gets it as well.
func (s *session) backgroundReply(input string) bool {
	background, ok := style.ParseBackground(input)
	if !ok {
		return false
	}

	if background != s.background {
		s.background = background
		s.recolor()
		_ = s.paint() // a failed repaint is retried by the next one
	}

	return true
}
