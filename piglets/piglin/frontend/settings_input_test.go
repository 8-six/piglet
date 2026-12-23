package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/settings"
)

// feed sends inputs to the open settings dialog.
func feed(tb testing.TB, s *session, inputs ...string) {
	tb.Helper()

	for _, input := range inputs {
		s.fedUntil = s.typedAt

		if !s.pickerInput(input) {
			tb.Errorf("%q was not taken", input)
		}
	}
}

func TestSettingsKey_ChangesAnExtensionsFields(t *testing.T) {
	s, _ := testSession(t)
	page := withPage(t, s)
	s.openSettings()
	s.picker.set.tab = "Page"

	feed(t, s, " ", "\x1b[B", "\x1b[C", "\x1b[B", "\r", "a", "b", "\r")

	doc := settings.LoadDoc(page.File)
	if on, _ := doc["on"].(bool); !on || doc["n"] != float64(2) || doc["name"] != "ab" {
		t.Fatalf("doc = %v", doc)
	}

	feed(t, s, "\x1b[114;5u")

	if _, kept := settings.LoadDoc(page.File)["name"]; kept {
		t.Error("ctrl+r did not reset the field")
	}

	feed(t, s, "\x1b")

	if s.localSettings {
		t.Error("esc did not close")
	}
}

func TestSettingsClickAndWheel_PickARow(t *testing.T) {
	s, _ := testSession(t)
	withPage(t, s)
	s.openSettings()

	if !s.settingsClick(1, "", 1) || s.picker.set.tab != "Page" {
		t.Fatalf("tab = %q", s.picker.set.tab)
	}

	if s.settingsClick(-1, "0", 1) || !s.settingsClick(-1, "2", 1) || s.picker.set.picked["Page"] != "p/n" {
		t.Errorf("picked = %v", s.picker.set.picked)
	}

	s.settingsWheel(1)

	if got := s.picker.set.picked["Page"]; got != "p/name" {
		t.Errorf("wheel picked %q", got)
	}
}

func TestActivateItem_CyclesPiGsValues(t *testing.T) {
	s, h := testSession(t)
	st := &settingsUI{pending: map[string]pendingValue{}}
	row := setRow{value: "b", item: &fe.Setting{ID: "x", Values: []string{"a", "b"}}}
	s.activate("n", st, row, 0)

	row.item = &fe.Setting{ID: "y", Submenu: true}
	s.activate("n", st, row, -1)
	s.activate("n", st, row, 0)

	if len(h.acts) != 2 || h.acts[0].Value != "a" || st.pending["x"].value != "a" || h.acts[1].Kind != fe.Choose {
		t.Errorf("acts = %+v", h.acts)
	}
}

func TestActivateItem_TurnsABooleanOnAndOff(t *testing.T) {
	s, h := testSession(t)
	item := &fe.Setting{ID: "x", Values: []string{"true", "false"}}
	st := &settingsUI{pending: map[string]pendingValue{}}

	for _, tt := range []struct{ shown, want string }{{"on", "false"}, {"off", "true"}} {
		row := setRow{value: tt.shown, item: item}

		for _, dir := range []int{-1, 0, 1} {
			h.acts = nil

			s.activate("n", st, row, dir)

			if len(h.acts) != 1 || h.acts[0].Value != tt.want || !row.boolean() {
				t.Errorf("%s, dir %d: acts = %+v", tt.shown, dir, h.acts)
			}
		}
	}
}

func TestSettingsKey_TakesEnterRightAfterAFilter(t *testing.T) {
	s, h := testSession(t)
	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "n", Node: fe.Settings{}})

	s.act(fe.Action{Node: "n", Kind: fe.Filter, Value: "x"})

	if len(h.acts) != 1 || !s.pickerInput("\r") {
		t.Errorf("enter was read as PiG's own key; acts = %+v", h.acts)
	}
}
