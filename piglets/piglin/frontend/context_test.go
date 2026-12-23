package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/piglin/frontend/corestate"
	"github.com/8-six/piglin/frontend/ctxwindow"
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

func TestReadItem_CutsAtTheLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "item")

	err := os.WriteFile(path, []byte(strings.Repeat("x", itemReadLimit+5)), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	got, err := readItem(path)
	if err != nil || !strings.HasSuffix(got, "(cut at 1 MiB)") {
		t.Errorf("read %d bytes, %v", len(got), err)
	}

	_, err = readItem(path + "-missing")
	if err == nil {
		t.Error("a missing file was read")
	}
}
