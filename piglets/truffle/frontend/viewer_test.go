package frontend

import "testing"

func TestViewers_EachKindHasAViewThatScrolls(t *testing.T) {
	s, _ := testSession(t)

	for kind := viewerKeys; kind <= viewerReport; kind++ {
		s.viewer = kind

		v, ok := s.viewerOf(kind)
		if !ok || v.Scroll == nil || len(v.Render().Lines) == 0 {
			t.Errorf("viewer %d does not draw", kind)
		}
	}

	if _, ok := s.viewerOf(viewerNone); ok || !s.closeViewer() || s.scroller() != (stillView{}) {
		t.Error("no viewer has a view")
	}
}

func TestViewerInput_ReadingKeysScrollAndClose(t *testing.T) {
	s, _ := testSession(t)
	s.openKeybinds()

	for _, input := range []string{"j", "k", " ", "g", "G", "z"} {
		if !s.viewerInput(input) || !s.viewerOpen() {
			t.Errorf("%q closed the view or passed it", input)
		}
	}

	if s.viewerInput("\x03") || !s.viewerInput("q") || s.viewerOpen() || s.takesClicks() {
		t.Error("closing is wrong")
	}
}

func TestViewerClick_OutsideCloses(t *testing.T) {
	s, _ := testSession(t)
	s.openQuota()

	if !s.takesClicks() || s.viewerClick(pane{id: paneID{kind: paneModal}}, mousePoint{}) {
		t.Error("a click inside closed it")
	}

	if !s.viewerClick(pane{id: paneID{kind: paneChat}}, mousePoint{}) || s.viewerOpen() {
		t.Error("a click outside did not close it")
	}
}
