package frontend

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/settings"
)

func TestSettingsBlock_DrawsTheTabAndItsHelp(t *testing.T) {
	s, _ := testSession(t)
	withPage(t, s)
	s.openSettings()
	s.picker.set.tab = "Page"

	text := ansi.Strip(strings.Join(s.settingsBlock(localSettingsID, s.localSettingsNode()).Lines, "\n"))
	for _, want := range []string{tabsTitle, "Page", "Group", "Switch", "Count", "toggle"} {
		if !strings.Contains(text, want) {
			t.Errorf("dialog lacks %q", want)
		}
	}
}

func TestSettingRowHints_ByKind(t *testing.T) {
	keys := func(hints []dialog.Hint) []string {
		out := make([]string, len(hints))
		for i, h := range hints {
			out[i] = h.Desc
		}

		return out
	}

	for _, tt := range []struct {
		field settings.Field
		want  []string
	}{
		{settings.Field{Type: settings.TypeBool}, []string{"toggle"}},
		{settings.Field{Type: settings.TypeInt}, []string{"change", "edit"}},
		{settings.Field{Type: settings.TypeString}, []string{"edit"}},
	} {
		if got := keys(settingRowHints(setRow{field: &tt.field}, false)); !slices.Equal(got, tt.want) {
			t.Errorf("%s = %q", tt.field.Type, got)
		}
	}

	s := &session{}
	field := editor.NewField("")

	if got := s.settingsHints(&settingsUI{edit: &field}, setTab{}, 0); len(got) != 2 {
		t.Errorf("edit hints = %+v", got)
	}
}

func TestOpenSettings_AsksPiGForTheWholeDialog(t *testing.T) {
	s, _ := testSession(t)
	withEditor(s, "")

	sent := make(chan string, 1)
	s.env.Send = func(text string) { sent <- text }
	s.openSettings()

	if got := <-sent; got != settingsCommand || s.localSettings {
		t.Errorf("sent = %q, local = %v", got, s.localSettings)
	}
}

func TestSettingsState_ReopensOnTheLastTab(t *testing.T) {
	s, _ := testSession(t)
	tabs := []setTab{{name: "A"}, {name: "B"}}
	s.settingsState("one", tabs).tab = "B"
	s.settingsState("one", tabs)

	if got := s.settingsState("two", tabs).tab; got != "B" {
		t.Errorf("tab = %q", got)
	}
}
