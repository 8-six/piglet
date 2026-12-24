package frontend

import (
	"slices"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/editor"
)

func TestFilterKeys_TurnOneQueryIntoAnother(t *testing.T) {
	if got := filterKeys("abc", "abd"); !slices.Equal(got, []string{"\x7f", "d"}) {
		t.Errorf("keys = %q", got)
	}
}

func TestPickerInput_DrivesPiGsSelector(t *testing.T) {
	s, h := testSession(t)
	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "n", Node: selector()})

	for _, input := range []string{"\x1b[13u", "\x1b[27u"} {
		s.fedUntil = s.typedAt

		if !s.pickerInput(input) {
			t.Errorf("%q was not taken", input)
		}

		s.picker.fed = nil
	}

	want := []fe.Action{{Node: "n", Kind: fe.Choose, Item: "a"}, {Node: "n", Kind: fe.Dismiss}}
	if !slices.EqualFunc(h.acts, want, func(a, b fe.Action) bool {
		return a.Node == b.Node && a.Kind == b.Kind && a.Item == b.Item
	}) {
		t.Errorf("acts = %+v", h.acts)
	}
}

func TestConfirmKey_AnswersYesOrNo(t *testing.T) {
	s, h := testSession(t)
	n := selector()
	n.Confirm = "sure?"
	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "n", Node: n})

	s.pickerInput("y")
	s.fedUntil = s.typedAt
	s.pickerInput("n")

	if len(h.acts) != 2 || h.acts[0].Kind != fe.Choose || h.acts[1].Kind != fe.Dismiss {
		t.Errorf("acts = %+v", h.acts)
	}
}

func TestPickerInput_TurnsViewsAndJumps(t *testing.T) {
	s, h := testSession(t)
	n := selector()
	n.Searchable = true
	n.Tabs, n.Tab = []fe.SelectorTab{{ID: "x"}, {ID: "y"}, {ID: "z"}}, "x"
	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "n", Node: n})

	press := func(input string) fe.Action {
		s.fedUntil = s.typedAt
		s.picker.flight, h.acts = "", nil

		if !s.pickerInput(input) || len(h.acts) != 1 {
			t.Fatalf("%q: acts = %+v", input, h.acts)
		}

		return h.acts[0]
	}

	if a := press("\t"); a.Kind != fe.SwitchTab || a.Item != "y" {
		t.Errorf("tab = %+v", a)
	}

	if s.pickerInput("\x0f") || !s.pickerInput("\x0f") {
		t.Error("PiG feeds one key back for one turn")
	}

	if a := press("\x1b[9;2u"); a.Kind != fe.SwitchTab || a.Item != "z" {
		t.Errorf("shift+tab = %+v", a)
	}

	if a := press("\x1b[F"); a.Kind != fe.Highlight || a.Item != n.Items[len(n.Items)-1].ID {
		t.Errorf("end = %+v", a)
	}
}

func TestPickerInput_ReadingKeysMoveAListWithoutAFilter(t *testing.T) {
	s, h := testSession(t)
	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "n", Node: selector()})
	s.pickerInput("j")
	s.pickerInput("q")

	if len(h.acts) != 2 || h.acts[0].Kind != fe.Highlight || h.acts[1].Kind != fe.Dismiss {
		t.Errorf("acts = %+v", h.acts)
	}
}

func TestPickerInput_EscClearsTheFilterFirst(t *testing.T) {
	s, h := testSession(t)
	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "n", Node: selector()})
	s.picker.node, s.picker.filter = "n/selector", editor.NewField("abc")

	if !s.pickerInput("\x1b") || s.picker.filter.String() != "" || len(h.acts) != 0 {
		t.Errorf("filter = %q, acts = %+v", s.picker.filter.String(), h.acts)
	}
}
