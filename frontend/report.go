package frontend

import (
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/report"
)

// openReport shows one of the report viewers (/tools, /cost, /prompts) from the live file's data.
func (s *session) openReport(title string) {
	s.refreshLive()
	s.syncReport()
	s.reportView.Open(title)
	s.viewer = viewerReport
	s.clearHover()
	s.mouse.clearSelection()
}

// syncReport gives the report viewer the live file's data.
func (s *session) syncReport() {
	s.reportView.Tools = s.live.state.Tools
	s.reportView.Cost = s.live.state.Cost
	s.reportView.Prompt = s.live.state.SystemPrompt
}

// reportInput handles a key while a report viewer is open and reports whether it took it.
func (s *session) reportInput(input string) bool {
	closes, taken := s.reportView.Key(input)
	if !taken {
		return false
	}

	if closes {
		hidden := s.hidesReport(s.reportOverlay)
		s.closeViewer()
		s.mouse.clearSelection()
		_ = s.paint() // a failed repaint is retried by the next one

		return !hidden
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

const (
	// contextReportTitle is the first row of the report screen truffle-core opens for a typed /context.
	contextReportTitle  = "Context"
	quotaReportTitle    = "Quota"
	agentsReportTitle   = "Agents"
	todoReportTitle     = "To-Do"
	prunedReportTitle   = "Pruned Results"
	sessionsReportTitle = "Sessions"
	minReportLines      = 2 // the title row and the close marker
)

// reportTitle is the title of an overlay that is one of the extension's report screens or overlay markers, ""
// otherwise. The last row carries the close marker the extension's report screen draws.
func reportTitle(o fe.Overlay) string {
	if len(o.Lines) < minReportLines {
		return ""
	}

	title := strings.TrimSpace(ansi.Strip(o.Lines[0]))

	switch title {
	case contextReportTitle, report.TitleTools, report.TitleCost, report.TitlePrompts,
		quotaReportTitle, agentsReportTitle, todoReportTitle,
		prunedReportTitle, sessionsReportTitle:
	default:
		return ""
	}

	if !strings.Contains(ansi.Strip(o.Lines[len(o.Lines)-1]), "esc close") {
		return ""
	}

	return title
}

// adoptReport shows a frontend viewer in place of the report screen a typed slash command opened, so every road to the
// report looks the same.
func (s *session) adoptReport() {
	id, title := "", ""

	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok {
			if t := reportTitle(o); t != "" {
				id, title = e.id, t

				break
			}
		}
	}

	if id == "" || id == s.reportOverlay {
		if id == "" {
			s.reportOverlay, s.reportViewer = "", viewerNone
		}

		return
	}

	s.reportOverlay, s.reportViewer = id, viewerNone

	if s.viewerOpen() || s.choose.open {
		return
	}

	s.refreshLive()
	openMarkerOverlay(s, title)
	s.reportViewer = s.viewer
}

// openMarkerOverlay opens the frontend viewer that stands in for the extension marker title.
func openMarkerOverlay(s *session, title string) {
	switch title {
	case contextReportTitle:
		s.openContext()
	case report.TitleTools, report.TitleCost, report.TitlePrompts:
		s.openReport(title)
	case quotaReportTitle:
		s.openQuota()
	case agentsReportTitle:
		s.openAgents()
	case todoReportTitle:
		s.openTodo()
	case prunedReportTitle:
		s.openPruned()
	case sessionsReportTitle:
		s.openSessions()
	default:
	}
}

// closeViewerAndOverlay closes the open viewer and, when it stood in for an extension overlay, clicks that overlay
// away: a key the viewer takes never reaches PiG, so the overlay would otherwise stay open undrawn.
func (s *session) closeViewerAndOverlay() bool {
	id := s.reportOverlay
	hidden := s.hidesReport(id)
	was := s.closeViewer()

	if hidden && s.env.Click != nil {
		s.env.Click(fe.Click{Node: id, Row: 0, Column: 0, Count: 1})
	}

	return was
}
