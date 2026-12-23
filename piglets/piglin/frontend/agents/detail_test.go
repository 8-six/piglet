package agents

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func text(lines []string) string { return ansi.Strip(strings.Join(lines, "\n")) }

func TestModePage_ShowsDefaults(t *testing.T) {
	got := text(modePage(style.Palette{}, Mode{Name: "plan", Role: "primary", Active: true}, 60))

	for _, want := range []string{"primary · active", "default", "all", "none", "from settings", "No description."} {
		if !strings.Contains(got, want) {
			t.Errorf("page lacks %q:\n%s", want, got)
		}
	}
}

func TestView_PlainKeysActOnTheFocusedMode(t *testing.T) {
	v := &View{Data: sample()}

	if v.plain("m") != SwitchMode || len(v.hints()) != len(listHint)+1 || v.plain("q") != Close {
		t.Error("a primary mode does not switch")
	}

	v.Cursor = 1

	if v.plain("m") != None || len(v.hints()) != len(listHint) {
		t.Error("the session switches to a subagent mode")
	}
}
