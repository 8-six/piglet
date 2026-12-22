package frontend

import (
	"slices"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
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
