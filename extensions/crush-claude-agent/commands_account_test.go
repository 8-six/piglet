package crushclaudeagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readDoc(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	doc := map[string]json.RawMessage{}

	err = json.Unmarshal(data, &doc)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}

	return doc
}

func TestAccountCommandRecordsTheWorkspacesProfile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "pig-crush", "claude.json")
	writeSettings(t, file, `{"provider":{"fastMode":true},"accounts":{"profiles":{"work":"/w"}}}`)

	h := serveApp(t, appIn(t, dir))

	if resp := h.command(AccountCommand, "work"); resp.Error != nil {
		t.Fatalf("/account work: %v", resp.Error.Message)
	}

	doc := readDoc(t, file)

	var accountsDoc struct {
		Workspaces map[string]string `json:"workspaces"`
	}

	err := json.Unmarshal(doc["accounts"], &accountsDoc)
	if err != nil || accountsDoc.Workspaces[h.cwd] != "work" {
		t.Errorf("accounts = %s, %v; want %s on work", doc["accounts"], err, h.cwd)
	}

	if !strings.Contains(
		string(doc["provider"]), `"fastMode": true`,
	) && !strings.Contains(string(doc["provider"]), `"fastMode":true`) {
		t.Errorf("provider settings lost: %s", doc["provider"])
	}

	if n := h.notices(); len(n) == 0 || !strings.HasPrefix(
		n[len(n)-1], "This workspace uses work from the next new session",
	) {
		t.Errorf("notices = %v", n)
	}
}

func TestAccountCommandRefusesAnUnknownProfile(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, filepath.Join(dir, "pig-crush", "claude.json"), `{"accounts":{"profiles":{"work":"/w"}}}`)

	resp := serveApp(t, appIn(t, dir)).command(AccountCommand, "nope")
	if resp.Error == nil || !strings.Contains(resp.Error.Message, `no account "nope"`) {
		t.Errorf("response = %+v", resp)
	}
}

func TestAccountCommandSaysHowToAddProfiles(t *testing.T) {
	dir := t.TempDir()
	h := serveApp(t, appIn(t, dir))

	if resp := h.command(AccountCommand, "work"); resp.Error != nil {
		t.Fatalf("/account: %v", resp.Error.Message)
	}

	want := "No accounts: add accounts.profiles to " + filepath.Join(dir, "pig-crush", "claude.json")
	if n := h.notices(); len(n) == 0 || !strings.HasPrefix(n[0], want) {
		t.Errorf("notices = %v, want one starting %q", n, want)
	}
}

func TestAccountCommandWithoutAScreenListsTheProfiles(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, filepath.Join(dir, "pig-crush", "claude.json"), `{"accounts":{"profiles":{"work":"/w","home":"/h"}}}`)

	h := serveApp(t, appIn(t, dir))
	h.command(AccountCommand, "")

	if n := h.notices(); len(n) != 1 || n[0] != "Accounts: home, work" {
		t.Errorf("notices = %v", n)
	}
}

// The reference kept its settings in claude-bridge.json. The command reads it while claude.json is missing and writes
// claude.json, leaving the old file as it was.
func TestAccountCommandMovesTheReferencesFileForwardOnWrite(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "claude-bridge.json")
	text := `{"provider":{"webTools":false},"accounts":{"profiles":{"work":"/w"}}}`
	writeSettings(t, legacy, text)

	h := serveApp(t, appIn(t, dir))
	if resp := h.command(AccountCommand, "work"); resp.Error != nil {
		t.Fatalf("/account: %v", resp.Error.Message)
	}

	doc := readDoc(t, filepath.Join(dir, "pig-crush", "claude.json"))
	if !strings.Contains(string(doc["provider"]), "webTools") || !strings.Contains(string(doc["accounts"]), `"work"`) {
		t.Errorf("claude.json = %v", doc)
	}

	if got, _ := os.ReadFile(legacy); string(got) != text {
		t.Errorf("the old file changed: %s", got)
	}
}
