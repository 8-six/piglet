package agents

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/frontend/style"
)

func TestView_ListHasBothSections(t *testing.T) {
	v := &View{Data: sample()}
	got := v.listLines(style.Palette{}, 80, -1)
	all := text(got.lines)

	for _, want := range []string{"Subagents", "plan-a-1", "look", "Agents", "explore", activeMark} {
		if !strings.Contains(all, want) {
			t.Errorf("list lacks %q:\n%s", want, all)
		}
	}

	if len(got.itemLine) != len(v.items()) || len(got.rowAt) != len(got.lines) {
		t.Errorf("layout = %v", got.itemLine)
	}
}

func TestView_EmptyListExplainsItself(t *testing.T) {
	v := &View{}
	all := text(v.listLines(style.Palette{}, 200, -1).lines)

	if !strings.Contains(all, noRuns) || !strings.Contains(all, noModes) {
		t.Errorf("empty list:\n%s", all)
	}
}
