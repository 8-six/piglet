package agents

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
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

func TestView_RunPageShowsTaskAndReport(t *testing.T) {
	v := &View{}
	run := Run{
		ID: "r1", Mode: "explore", Status: Running, Turns: 2, MaxTurns: 9, Tokens: 1500, Output: 200,
		Tool: "read", Branch: "b", Error: "boom", Description: "find it",
	}
	got := text(v.runPage(style.Palette{}, run, 60))

	for _, want := range []string{"r1 (explore)", "2 turns of 9", "written", "read", "boom", "find it", "No report yet."} {
		if !strings.Contains(got, want) {
			t.Errorf("page lacks %q:\n%s", want, got)
		}
	}

	if tokensText(Run{}) != "none yet" || limit(0) != "" || turnsText(1) != "1 turn" || firstText(" ", "") != "" {
		t.Error("fallbacks are wrong")
	}
}

func TestView_PlainKeysActOnTheFocusedItem(t *testing.T) {
	v := &View{Data: sample()}

	if v.plain("x") != StopRun || v.plain("m") != None {
		t.Error("a live run does not stop")
	}

	v.Cursor = 2

	if v.plain("m") != SwitchMode || v.plain("x") != None || v.plain("q") != Close {
		t.Error("a primary mode does not switch")
	}
}
