package frontend

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/frontend/corestate"
	"github.com/8-six/piglin/frontend/ctxwindow"
	"github.com/8-six/piglin/frontend/modelpicker"
)

func TestContextViewer_OpensAndCloses(t *testing.T) {
	s, h := testSession(t)
	s.live.state.Context = &ctxwindow.Data{Model: "m", Window: 100, Used: 10}
	s.openPruning()

	if s.viewer != viewerContext {
		t.Fatalf("viewer = %d", s.viewer)
	}

	if !s.contextInput("\x1b") || h.out.Len() == 0 {
		t.Error("esc was not taken")
	}

	if contextData(corestate.Live{}).Window != 0 || s.contextClick(mousePoint{}) {
		t.Error("no report has data")
	}
}

func TestCutItem_CutsAtTheLimit(t *testing.T) {
	if got := cutItem(strings.Repeat("x", itemReadLimit+5)); !strings.HasSuffix(got, "(cut at 1 MiB)") {
		t.Errorf("a long text has %d bytes", len(got))
	}

	if got := cutItem("short"); got != "short" {
		t.Errorf("a short text = %q", got)
	}
}

func TestSyncContext_NamesTheModel(t *testing.T) {
	s, _ := testSession(t)
	s.live.state.Models = &modelpicker.List{Available: []modelpicker.Model{{Provider: "p", ID: "m-1", Name: "Model One"}}}

	for id, want := range map[string]string{"m-1": "Model One", "m-2": "m-2"} {
		s.live.state.Context = &ctxwindow.Data{Model: id, Window: 100, Used: 10}
		s.syncContext()

		if s.ctx.Data.Model != want {
			t.Errorf("model = %q, want %q", s.ctx.Data.Model, want)
		}
	}
}
