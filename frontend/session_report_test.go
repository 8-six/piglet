package frontend

import (
	"testing"

	"github.com/8-six/pig-crush/frontend/report"
)

func TestOpenReportLoadsTheLiveFileData(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	cost := &report.Cost{Output: 1000, OutputRate: 2}
	s.live.state.Tools = []report.Tool{{Name: "read", Active: true}}
	s.live.state.Cost = cost
	s.live.state.SystemPrompt = "You are PiG."

	s.openReport(report.TitleCost)

	if s.viewer != viewerReport || s.reportView.Title != report.TitleCost || s.reportView.Cost != cost {
		t.Fatalf("viewer = %v, title = %q, cost = %+v", s.viewer == viewerReport, s.reportView.Title, s.reportView.Cost)
	}

	if len(s.reportView.Tools) != 1 || s.reportView.Tools[0].Name != "read" || s.reportView.Prompt != "You are PiG." {
		t.Errorf("report data = tools %+v, prompt %q", s.reportView.Tools, s.reportView.Prompt)
	}
}

func TestReportInputClosesAndKeepsCtrlCForPiG(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openReport(report.TitleTools)

	if !s.reportInput("\x1b") || s.viewer != viewerNone {
		t.Fatalf("escape: viewer = %v, want it closed", s.viewer)
	}

	s.openReport(report.TitleTools)

	if s.reportInput("\x03") || s.viewer != viewerReport {
		t.Fatalf("ctrl+c: viewer = %v, want it left open for PiG", s.viewer)
	}
}

func TestReportInputPassesEscapeToPiGWhenItHidesAnExtensionReport(t *testing.T) {
	s := reportSession(report.TitleTools)
	s.adoptReport()

	if s.reportInput("\x1b") {
		t.Error("escape was kept: PiG's report would stay open and undrawn")
	}

	if s.viewer != viewerNone || s.hidesReport("report") {
		t.Error("the report viewer is still open, or still hides the report")
	}
}
