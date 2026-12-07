package frontend

import (
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func reportSession(first string) *session {
	s := &session{columns: 120, rows: 40}
	s.overlay = nodes{{id: "report", node: fe.Overlay{Lines: []string{first, "", "body", "", "esc close"}, Width: 66}}}

	return s
}

func TestTypedContextReportBecomesTheContextOverlay(t *testing.T) {
	s := reportSession("\x1b[38;5;1mContext\x1b[0m")
	s.adoptContext()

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

	s.adoptContext()

	if s.viewer == viewerContext {
		t.Error("the same report was taken over twice")
	}

	s.overlay = nil
	s.adoptContext()
	s.overlay = nodes{{id: "report2", node: fe.Overlay{Lines: []string{"Context", "", "x", "", "esc close"}}}}
	s.adoptContext()

	if s.viewer != viewerContext {
		t.Error("a later report was not taken over")
	}
}

func TestOtherReportsStayTheExtensions(t *testing.T) {
	s := reportSession("Tools")
	s.adoptContext()

	if s.viewer == viewerContext || s.hidesReport("report") {
		t.Error("took over a report that is not the context's")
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
