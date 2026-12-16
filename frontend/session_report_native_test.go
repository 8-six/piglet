package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/report"
)

func reportSession(first string) *session {
	s := &session{columns: 120, rows: 40}
	s.overlay = nodes{{id: "report", node: fe.Overlay{Lines: []string{first, "", "body", "", "esc close"}, Width: 66}}}

	return s
}

func TestTypedContextReportBecomesTheContextOverlay(t *testing.T) {
	s := reportSession("\x1b[38;5;1mContext\x1b[0m")
	s.adoptReport()

	if s.viewer != viewerContext || !s.hidesReport("report") {
		t.Fatalf("context open = %v, hidden = %v", s.viewer == viewerContext, s.hidesReport("report"))
	}

	if !s.HandleInput("\x1b[A") {
		t.Error("the overlay did not take a scroll key")
	}

	if s.HandleInput("\x1b") {
		t.Error("the closing key was kept: PiG's report would stay open and undrawn")
	}

	if s.viewer == viewerContext || s.hidesReport("report") {
		t.Error("the Context overlay is still open, or still hides the report")
	}

	s.adoptReport()

	if s.viewer == viewerContext {
		t.Error("the same report was taken over twice")
	}

	s.overlay = nil
	s.adoptReport()
	s.overlay = nodes{{id: "report2", node: fe.Overlay{Lines: []string{"Context", "", "x", "", "esc close"}}}}
	s.adoptReport()

	if s.viewer != viewerContext {
		t.Error("a later report was not taken over")
	}
}

func TestTypedReportScreensBecomeTheReportViewer(t *testing.T) {
	for _, title := range []string{report.TitleTools, report.TitleCost, report.TitlePrompts} {
		t.Run(title, func(t *testing.T) {
			s := reportSession(title)
			s.adoptReport()

			if s.viewer != viewerReport || !s.hidesReport("report") || s.reportView.Title != title {
				t.Fatalf("viewer = %v, hidden = %v, title = %q", s.viewer == viewerReport, s.hidesReport("report"),
					s.reportView.Title)
			}

			if s.HandleInput("\x1b") {
				t.Error("the closing key was kept: PiG's report would stay open and undrawn")
			}

			if s.viewer != viewerNone || s.hidesReport("report") {
				t.Error("the report viewer is still open, or still hides the report")
			}
		})
	}
}

func TestTypedOverlayCommandsBecomeTheirOverlays(t *testing.T) {
	cases := []struct {
		title  string
		viewer viewerKind
	}{
		{quotaReportTitle, viewerQuota},
		{checkpointsReportTitle, viewerCheckpoints},
		{agentsReportTitle, viewerAgents},
		{todoReportTitle, viewerTodo},
		{prunedReportTitle, viewerPruned},
	}

	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			s := reportSession(tc.title)
			s.adoptReport()

			if s.viewer != tc.viewer || !s.hidesReport("report") {
				t.Fatalf("viewer = %v, hidden = %v, want %v", s.viewer, s.hidesReport("report"), tc.viewer)
			}

			var clicks []fe.Click

			s.env.Click = func(click fe.Click) { clicks = append(clicks, click) }

			if !s.HandleInput("\x1b") || s.viewer != viewerNone || s.hidesReport("report") {
				t.Fatalf("esc: viewer = %v, hidden = %v, want the overlay closed", s.viewer, s.hidesReport("report"))
			}

			if len(clicks) != 1 || clicks[0].Node != "report" {
				t.Fatalf("clicks = %+v, want one on the hidden marker", clicks)
			}
		})
	}
}

func TestTypedSessionsMarkerBecomesTheSessionList(t *testing.T) {
	s := reportSession(sessionsReportTitle)
	s.adoptReport()

	if s.viewer != viewerSessions || !s.hidesReport("report") {
		t.Fatalf("showing sessions = %v, hidden = %v", s.viewer == viewerSessions, s.hidesReport("report"))
	}

	if s.HandleInput("\x1b") {
		t.Error("the closing key was kept: PiG's marker overlay would stay open and undrawn")
	}

	if s.viewer != viewerNone || s.hidesReport("report") {
		t.Error("the session list is still open, or still hides the marker overlay")
	}
}

func TestUnmarkedOrUnknownReportsStayTheExtensions(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
	}{
		{"unknown title", []string{"Other", "", "body", "", "esc close"}},
		{"missing close marker", []string{"Tools", "", "body"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := &session{columns: 120, rows: 40}
			s.overlay = nodes{{id: "report", node: fe.Overlay{Lines: tc.lines, Width: 66}}}
			s.adoptReport()

			if s.viewer != viewerNone || s.hidesReport("report") {
				t.Error("took over an overlay that is not a report screen")
			}
		})
	}
}

func TestEscapeOnOurOwnContextOverlayStaysWithUs(t *testing.T) {
	// Opened by its key, the overlay stands in for no report of PiG's, so esc must not reach PiG, where it would abort
	// a running turn.
	s := &session{columns: 120, rows: 40}
	s.openContext()

	if !s.contextInput("\x1b") {
		t.Fatal("esc on our own Context overlay went on to PiG")
	}
}

func TestMouseCloseOfContextAlsoClicksAwayTheHiddenReport(t *testing.T) {
	s := reportSession("Context")
	s.adoptReport()

	var clicks []fe.Click

	s.env.Click = func(click fe.Click) { clicks = append(clicks, click) }

	if !s.viewerClick(pane{id: paneID{kind: paneChat}}, mousePoint{Row: 1, Col: 1}) || s.viewer != viewerNone {
		t.Fatalf("a click outside left viewer %v open", s.viewer)
	}

	if len(clicks) != 1 || clicks[0].Node != "report" || clicks[0].Row != 0 || clicks[0].Column != 0 {
		t.Fatalf("clicks = %+v, want one on the hidden report", clicks)
	}
}

func TestMouseCloseOfReportViewerAlsoClicksAwayTheHiddenReport(t *testing.T) {
	s := reportSession(report.TitleTools)
	s.adoptReport()

	var clicks []fe.Click

	s.env.Click = func(click fe.Click) { clicks = append(clicks, click) }

	if !s.viewerClick(pane{id: paneID{kind: paneChat}}, mousePoint{Row: 1, Col: 1}) || s.viewer != viewerNone {
		t.Fatalf("a click outside left viewer %v open", s.viewer)
	}

	if len(clicks) != 1 || clicks[0].Node != "report" {
		t.Fatalf("clicks = %+v, want one on the hidden report", clicks)
	}
}

func TestMouseCloseOfOurOwnContextOverlaySendsNoReportClick(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openContext()

	var clicks []fe.Click

	s.env.Click = func(click fe.Click) { clicks = append(clicks, click) }

	if !s.viewerClick(pane{id: paneID{kind: paneChat}}, mousePoint{Row: 1, Col: 1}) || s.viewer != viewerNone {
		t.Fatalf("a click outside left viewer %v open", s.viewer)
	}

	if len(clicks) != 0 {
		t.Fatalf("clicks = %+v, want none without a report", clicks)
	}
}
