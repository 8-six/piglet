package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/report"
)

func TestReportTitle_NeedsATitleAndACloseMarker(t *testing.T) {
	for _, tt := range []struct {
		lines []string
		want  string
	}{
		{[]string{"Context", "esc close"}, contextReportTitle},
		{[]string{report.TitleCost, "x", "esc close"}, report.TitleCost},
		{[]string{"Context", "body"}, ""},
		{[]string{"Other", "esc close"}, ""},
		{[]string{"Context"}, ""},
	} {
		if got := reportTitle(fe.Overlay{Lines: tt.lines}); got != tt.want {
			t.Errorf("%q = %q", tt.lines, got)
		}
	}
}

func TestAdoptReport_OpensTheViewerAndClosesBoth(t *testing.T) {
	s, h := testSession(t)
	overlay := fe.Overlay{Lines: []string{report.TitleTools, "esc close"}}
	s.overlay.apply(fe.Op{Kind: fe.Insert, ID: "o", Node: overlay})
	s.adoptReport()

	if s.viewer != viewerReport || s.reportViewer != viewerReport || !s.hidesReport("o") {
		t.Fatalf("viewer = %d", s.viewer)
	}

	if !s.closeViewerAndOverlay() || len(h.clicks) != 1 || h.clicks[0].Node != "o" {
		t.Errorf("clicks = %+v", h.clicks)
	}

	s.overlay = nil
	s.adoptReport()

	if s.reportOverlay != "" {
		t.Errorf("overlay = %q", s.reportOverlay)
	}
}

func TestReportInput_EscClosesAndGoesOnToPiG(t *testing.T) {
	s, _ := testSession(t)
	s.openReport(report.TitleCost)
	s.reportOverlay, s.reportViewer = "o", viewerReport

	if s.reportInput("\x1b") || s.viewerOpen() {
		t.Error("the overlay PiG holds did not get the esc")
	}
}

func TestAdoptReport_TodoOpensThePageAndClosesTheMarker(t *testing.T) {
	s, h := testSession(t)
	writeLive(t, `{"todos":[{"content":"a"}]}`)
	s.overlay.apply(fe.Op{Kind: fe.Insert, ID: "o", Node: fe.Overlay{Lines: []string{todoReportTitle, "esc close"}}})
	s.adoptReport()

	if s.viewerOpen() || !s.workOpen || s.page() != pageTodos || !s.hidesReport("o") || len(h.clicks) != 1 {
		t.Errorf("viewer = %d, page = %q, clicks = %+v", s.viewer, s.page(), h.clicks)
	}
}
