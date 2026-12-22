package frontend

import (
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func selector() fe.Selector {
	return fe.Selector{Selected: "a", Items: []fe.SelectorItem{{ID: "a"}, {ID: "b"}, {ID: "c"}}}
}

func TestHighlight_QueuesWhileOneIsInFlight(t *testing.T) {
	s, h := testSession(t)
	n := selector()
	s.highlight("n", n, "c")
	s.highlight("n", n, "b")

	if len(h.acts) != 1 || s.picker.queued != "b" || s.current("a") != "b" {
		t.Fatalf("acts = %+v, queued %q", h.acts, s.picker.queued)
	}

	n.Selected = "c"
	s.settle("n", n)

	if len(h.acts) != 2 || h.acts[1].Item != "b" || s.picker.queued != "" {
		t.Errorf("acts = %+v", h.acts)
	}
}

func TestSyncFilter_KeepsWhatWasJustTyped(t *testing.T) {
	s := &session{}
	s.syncFilter("a", "x")

	s.picker.filter.Text = []rune("typed")
	s.picker.typed = time.Now()
	s.syncFilter("a", "x")

	if s.filterInput().Text != "typed" {
		t.Error("the typing was lost")
	}

	s.picker.typed = time.Time{}
	s.syncFilter("a", "y")

	if s.filterInput().Text != "y" {
		t.Error("PiG's query was ignored")
	}
}

func TestPickerNode_FindsSelectorsAndOwnSettings(t *testing.T) {
	s, _ := testSession(t)

	if _, _, ok := s.pickerNode(); ok {
		t.Fatal("an empty dock has a picker")
	}

	s.localSettings = true

	if id, _, ok := s.pickerNode(); !ok || id != localSettingsID {
		t.Errorf("id = %q", id)
	}

	if isPickerEntry(entry{node: fe.Editor{}}) || !isPickerEntry(entry{node: fe.Selector{}}) {
		t.Error("picker entries are wrong")
	}
}
