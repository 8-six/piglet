package crushproviderclaude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/accounts"
)

func writeSettings(t *testing.T, path, text string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, []byte(text), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestAccountRecordsTheProfileTheSessionStartedOn(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, filepath.Join(dir, "pig-crush", "claude.json"),
		`{"accounts":{"default":"work","profiles":{"work":"/w/.claude","home":"/h/.claude"}}}`)

	h := serveApp(t, appIn(t, dir))

	for _, resp := range h.eventAll(sdk.EventSessionStart, map[string]any{}) {
		if resp.Error != nil {
			t.Fatalf("session_start: %v", resp.Error.Message)
		}
	}

	var recorded bool

	for _, c := range h.calls {
		if strings.Contains(string(c.Args), accounts.EntryType) && strings.Contains(string(c.Args), `"profile":"work"`) {
			recorded = true
		}
	}

	if !recorded {
		t.Errorf("no custom entry for profile work among %v", h.calls)
	}
}

func TestAccountDoesNothingWithoutProfiles(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, filepath.Join(dir, "pig-crush", "claude.json"), `{"provider":{"fastMode":true}}`)

	h := serveApp(t, appIn(t, dir))
	h.eventAll(sdk.EventSessionStart, map[string]any{})

	for _, c := range h.calls {
		if strings.Contains(string(c.Args), accounts.EntryType) {
			t.Errorf("an account entry was written without profiles: %v", c)
		}
	}
}

func TestAccountReadsTheReferencesFileUntilClaudeJSONExists(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, filepath.Join(dir, "claude-bridge.json"),
		`{"accounts":{"default":"work","profiles":{"work":"/w/.claude"}}}`)

	h := serveApp(t, appIn(t, dir))
	h.eventAll(sdk.EventSessionStart, map[string]any{})

	var recorded bool

	for _, c := range h.calls {
		recorded = recorded || strings.Contains(string(c.Args), `"profile":"work"`)
	}

	if !recorded {
		t.Errorf("the old file's profile was not used: %v", h.calls)
	}
}
