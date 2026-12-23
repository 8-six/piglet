package agents

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"

	"github.com/8-six/piglin/frontend/style"
)

func TestView_ListsTheModes(t *testing.T) {
	v := &View{Data: sample()}
	got := v.listLines(style.Palette{}, 80, -1)
	all := text(got.lines)

	for _, want := range []string{"plan", "explore", icon.Current.String(), "alt+w"} {
		if !strings.Contains(all, want) {
			t.Errorf("list lacks %q:\n%s", want, all)
		}
	}

	if len(got.itemLine) != len(v.Data.Modes) || len(got.rowAt) != len(got.lines) {
		t.Errorf("layout = %v", got.itemLine)
	}
}

func TestView_EmptyListExplainsItself(t *testing.T) {
	v := &View{}
	all := text(v.listLines(style.Palette{}, 200, -1).lines)

	if !strings.Contains(all, noModes) {
		t.Errorf("empty list:\n%s", all)
	}
}
