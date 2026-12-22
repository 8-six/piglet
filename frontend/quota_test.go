package frontend

import (
	"testing"

	"github.com/8-six/truffle/frontend/quota"
)

func TestQuotaViewer_CopiesAndCloses(t *testing.T) {
	s, h := testSession(t)
	s.openQuota()
	s.live.state.Quota = &quota.Data{Provider: "p"}
	s.syncQuota()

	if s.viewer != viewerQuota || s.quota.Data.Provider != "p" {
		t.Fatalf("viewer = %d, %+v", s.viewer, s.quota.Data)
	}

	if !s.quotaInput("c") || h.out.Len() == 0 || !s.quotaInput("\x1b") || s.viewerOpen() {
		t.Error("copy then esc did not work")
	}

	if s.quotaClick(mousePoint{}) {
		t.Error("a click off the rows was taken")
	}
}
