package pigquestion

import (
	"strings"
	"testing"
)

func TestTabWindow_KeepsTheOpenTabInView(t *testing.T) {
	t.Parallel()

	names := []string{"alpha", "bravo", "charlie", "delta"}

	start, end := tabWindow(names, 16, 2)
	if start > 2 || end <= 2 || end-start == len(names) {
		t.Errorf("window = %d..%d", start, end)
	}

	start, end = tabWindow(names, 200, 0)
	if start != 0 || end != len(names) {
		t.Errorf("wide window = %d..%d", start, end)
	}
}

func TestModel_TabLineEndsInSubmit(t *testing.T) {
	t.Parallel()

	m := newModel(two(false))
	line, spans := m.tabLine(nil, 60)

	if !strings.Contains(line, "Submit") || len(spans) != 3 {
		t.Errorf("line = %q, spans %v", line, spans)
	}
}

func TestTabTrack_MarksTheOpenTab(t *testing.T) {
	t.Parallel()

	if got := tabTrack(nil, [2]int{2, 5}, 8); got != "──━━━───" {
		t.Errorf("track = %q", got)
	}
}
