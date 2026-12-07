package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/ctxwindow"
	"github.com/8-six/pig-crush/frontend/sidebar"
)

func TestContextKeyOpensAndClosesTheOverlay(t *testing.T) {
	s := &session{columns: 120, rows: 40}

	if !s.shortcut("\x1b[99;6u") || s.viewer != viewerContext {
		t.Fatalf("the context key opened viewer %v", s.viewer)
	}

	if !s.viewerInput("\x1b[99;6u") || s.viewer != viewerNone {
		t.Fatalf("the context key again left viewer %v open", s.viewer)
	}
}

func TestContextEscapeCloses(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openContext()

	if !s.viewerInput("\x1b") || s.viewer != viewerNone {
		t.Fatalf("esc left viewer %v open", s.viewer)
	}
}

func TestContextClickOutsideCloses(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openContext()

	if !s.viewerClick(pane{id: paneID{kind: paneChat}}, mousePoint{Row: 1, Col: 1}) || s.viewer != viewerNone {
		t.Fatalf("a click outside left viewer %v open", s.viewer)
	}
}

func TestPruningOpensTheContextOverlay(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openPruning()

	if s.viewer != viewerContext {
		t.Fatalf("Pruning opened viewer %v, want the Context overlay", s.viewer)
	}
}

func TestContextDataIsEmptyBeforeTheReport(t *testing.T) {
	if got := contextData(sidebar.Live{}); got.Window != 0 || len(got.Categories) != 0 {
		t.Errorf("contextData = %+v, want the zero report", got)
	}
}

func TestOpenContextItemReadsTheSavedText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "item.txt")

	err := os.WriteFile(path, []byte("the whole message"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	s := &session{columns: 120, rows: 40}
	s.live.state.Context = &ctxwindow.Data{Window: 100, Used: 10, Categories: []ctxwindow.Category{{
		ID: "user", Label: "User messages", Tokens: 10, Preview: []ctxwindow.Item{{Title: "Msg", Path: path}},
	}}}
	s.openContext()
	s.ctx.Choose(0)

	if !s.contextInput("\r") || !s.ctx.Reading() || s.ctx.Text() != "the whole message" {
		t.Fatalf("enter on the item: reading %v, text %q", s.ctx.Reading(), s.ctx.Text())
	}
}

func TestOpenContextItemWithoutTextWarns(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.live.state.Context = &ctxwindow.Data{Window: 100, Used: 10, Categories: []ctxwindow.Category{{
		ID: "user", Label: "User messages", Tokens: 10, Preview: []ctxwindow.Item{{Title: "Msg"}},
	}}}
	s.openContext()
	s.ctx.Choose(0)
	s.contextInput("\r")

	if s.ctx.Reading() || s.mouse.toast == "" {
		t.Errorf("an item with no saved text: reading %v, toast %q", s.ctx.Reading(), s.mouse.toast)
	}

	if s.mouse.toastTimer != nil {
		s.mouse.toastTimer.Stop()
	}
}

func TestReadItemCutsLongFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.txt")

	err := os.WriteFile(path, make([]byte, itemReadLimit+10), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	text, err := readItem(path)
	if err != nil || len(text) > itemReadLimit+64 || !strings.HasSuffix(text, "(cut at 1 MiB)") {
		t.Errorf("readItem = %d bytes, %v", len(text), err)
	}
}
