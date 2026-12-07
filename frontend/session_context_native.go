package frontend

import (
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

// contextReportTitle is the first row of the report screen the crush extension opens for a typed /context. An
// extension's overlay carries no title of its own, so that row tells the screen apart.
const contextReportTitle = "Context"

// isContextReport reports an overlay that is the extension's /context report screen.
func isContextReport(o fe.Overlay) bool {
	if len(o.Lines) < 2 || strings.TrimSpace(ansi.Strip(o.Lines[0])) != contextReportTitle {
		return false
	}

	return strings.Contains(ansi.Strip(o.Lines[len(o.Lines)-1]), "esc close")
}

// adoptContext shows the Context overlay in place of the report screen a typed /context opened, so every road to the
// context figures looks the same. The report stays open underneath, undrawn, because only PiG can close it: the key
// that closes our overlay is passed on to PiG. It runs on every frame, and takes each report screen over once.
func (s *session) adoptContext() {
	id := ""

	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok && isContextReport(o) {
			id = e.id

			break
		}
	}

	if id == "" || id == s.ctxReport {
		s.ctxReport = id

		return
	}

	s.ctxReport = id

	if !s.viewerOpen() && !s.choose.open {
		s.openContext()
	}
}

// hidesReport reports the report screen that our Context overlay stands in for.
func (s *session) hidesReport(id string) bool {
	return id != "" && s.viewer == viewerContext && s.ctxReport == id
}
