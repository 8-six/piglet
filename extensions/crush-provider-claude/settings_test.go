package crushproviderclaude

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingsPageListsTheProviderSettingsWithTheReferencesDefaults(t *testing.T) {
	page := settingsPage("/agent/pig-crush/claude.json", "/agent/pig-crush/claude.json")

	if page.ID != "crush-provider-claude" || page.File != filepath.Join("/agent", "pig-crush", "claude.json") {
		t.Fatalf("page = %s %s", page.ID, page.File)
	}

	want := map[string]any{
		"provider.plan": "", "provider.longContextExtraUsage": false, "provider.fastMode": false,
		"provider.promptCacheTtl": "", "provider.webTools": true, "provider.strictMcpConfig": true,
		"provider.autoMemoryEnabled": false,
	}

	seen := map[string]bool{}

	for _, g := range page.Groups {
		for _, f := range g.Fields {
			if seen[f.Key] {
				t.Errorf("%s listed twice", f.Key)
			}

			seen[f.Key] = true

			if f.Label == "" || f.Help == "" || (f.Type != typeBool && f.Type != typeString) {
				t.Errorf("%s: label %q, help %q, type %q", f.Key, f.Label, f.Help, f.Type)
			}

			if def, ok := want[f.Key]; !ok || f.Default != def {
				t.Errorf("%s: default %v, want %v", f.Key, f.Default, def)
			}
		}
	}

	if len(seen) != len(want) {
		t.Errorf("fields = %v, want %d keys", seen, len(want))
	}

	data, err := json.Marshal(page)
	if err != nil || !strings.Contains(string(data), `"groups"`) {
		t.Errorf("marshal: %s %v", data, err)
	}
}

func TestSettingsPageOffersTheDefaultAccountOnlyWithProfiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "claude.json")

	if page := settingsPage(file, file); page.Groups[0].Title == "Account" {
		t.Error("an account group without profiles")
	}

	writeSettings(t, file, `{"accounts":{"profiles":{"work":"/w","home":"/h"}}}`)

	page := settingsPage(file, file)
	if g := page.Groups[0]; g.Title != "Account" || g.Fields[0].Key != "accounts.default" ||
		!strings.Contains(g.Fields[0].Help, "home, work") {
		t.Errorf("first group = %+v", g)
	}
}

func TestSettingsPageReadsTheProfilesFromTheSourceFile(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "claude-bridge.json")
	writeSettings(t, legacy, `{"accounts":{"profiles":{"work":"/w"}}}`)

	page := settingsPage(filepath.Join(dir, "pig-crush", "claude.json"), legacy)
	if page.Groups[0].Title != "Account" || page.File != filepath.Join(dir, "pig-crush", "claude.json") {
		t.Errorf("page = %+v", page)
	}
}

// Outside a host there is no agent directory, so there is no file to edit and nothing is announced.
func TestSettingsAnnouncerSaysNothingWithoutAnAgentDirectory(t *testing.T) {
	h := serveApp(t, newApp())

	for _, resp := range h.eventAll("session_start", map[string]any{}) {
		if resp.Error != nil {
			t.Fatalf("session_start: %v", resp.Error.Message)
		}
	}

	for _, c := range h.calls {
		if strings.Contains(string(c.Args), SettingsChannel) {
			t.Errorf("the page was announced outside a host: %v", c)
		}
	}
}
