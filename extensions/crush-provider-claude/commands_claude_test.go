package crushproviderclaude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/accounts"
)

func readDoc(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()

	//nolint:gosec // G304: the path comes from the session or the caller, not from untrusted input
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

func lastNotice(h *fakeHost) string {
	n := h.notices()
	if len(n) == 0 {
		return ""
	}

	return n[len(n)-1]
}

func TestClaudeCommandAnswersAnUnknownSubcommandWithItsUsage(t *testing.T) {
	h := serveApp(t, appIn(t, t.TempDir()))

	for _, args := range []string{"", "usage", "accounts"} {
		resp := h.command(ClaudeCommand, args)
		if resp.Error == nil || !strings.Contains(resp.Error.Message, "usage: /claude fast") {
			t.Errorf("/claude %s = %+v", args, resp)
		}
	}
}

func TestClaudeFastTurnsFastModeOnAndOff(t *testing.T) {
	a := appIn(t, t.TempDir())
	h := serveApp(t, a)

	if resp := h.command(ClaudeCommand, "fast on"); resp.Error != nil || !a.bridge.FastMode() {
		t.Fatalf("/claude fast on = %+v, fast %v", resp, a.bridge.FastMode())
	}

	if !strings.HasPrefix(lastNotice(h), "Claude fast mode on") {
		t.Errorf("notice = %q", lastNotice(h))
	}

	if h.command(ClaudeCommand, "fast"); a.bridge.FastMode() {
		t.Error("/claude fast did not toggle it off")
	}

	if resp := h.command(ClaudeCommand, "fast maybe"); resp.Error == nil {
		t.Error("/claude fast maybe was accepted")
	}
}

func TestClaudeAccountRecordsTheWorkspacesProfile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "pig-crush", "claude.json")
	writeSettings(t, file, `{"provider":{"fastMode":true},"accounts":{"profiles":{"work":"/w"}}}`)

	h := serveApp(t, appIn(t, dir))

	if resp := h.command(ClaudeCommand, "account work"); resp.Error != nil {
		t.Fatalf("/claude account work: %v", resp.Error.Message)
	}

	cfg, err := accounts.Load(file)
	if err != nil || cfg.Workspaces[h.cwd] != "work" {
		t.Errorf("accounts = %+v, %v; want %s on work", cfg, err, h.cwd)
	}

	if !strings.Contains(string(readDoc(t, file)["provider"]), "fastMode") {
		t.Error("provider settings lost")
	}

	if !strings.HasPrefix(lastNotice(h), "This workspace uses work from the next new session") {
		t.Errorf("notice = %q", lastNotice(h))
	}

	if resp := h.command(ClaudeCommand, "account work now"); resp.Error != nil {
		t.Fatalf("/claude account work now: %v", resp.Error.Message)
	}

	if !strings.HasPrefix(lastNotice(h), "This session now uses work") {
		t.Errorf("notice = %q", lastNotice(h))
	}
}

func TestClaudeAccountRefusesAnUnknownProfileAndSaysHowToAddOne(t *testing.T) {
	dir := t.TempDir()
	h := serveApp(t, appIn(t, dir))

	if h.command(ClaudeCommand, "account work"); !strings.Contains(lastNotice(h), "/claude add <name>") {
		t.Errorf("with no accounts, notice = %q", lastNotice(h))
	}

	writeSettings(t, filepath.Join(dir, "pig-crush", "claude.json"), `{"accounts":{"profiles":{"work":"/w"}}}`)

	resp := h.command(ClaudeCommand, "account nope")
	if resp.Error == nil || !strings.Contains(resp.Error.Message, `no account "nope"`) {
		t.Errorf("response = %+v", resp)
	}
}

func TestClaudeAddAndRemoveAnAccount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	dir := t.TempDir()
	file := filepath.Join(dir, "pig-crush", "claude.json")
	h := serveApp(t, appIn(t, dir))

	if resp := h.command(ClaudeCommand, "add work"); resp.Error != nil {
		t.Fatalf("/claude add work: %v", resp.Error.Message)
	}

	cfg, err := accounts.Load(file)
	if err != nil || cfg.Profiles["work"] != "~/.claude-work" {
		t.Fatalf("profiles = %v, %v", cfg.Profiles, err)
	}

	info, err := os.Stat(filepath.Join(home, ".claude-work"))
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("account directory = %v, %v; want it made, private", info, err)
	}

	if !strings.Contains(lastNotice(h), "CLAUDE_CONFIG_DIR=~/.claude-work claude") {
		t.Errorf("notice = %q, want how to log in", lastNotice(h))
	}

	for _, args := range []string{"add work", "add ../x", "add", "remove nope", "remove"} {
		if resp := h.command(ClaudeCommand, args); resp.Error == nil {
			t.Errorf("/claude %s was accepted", args)
		}
	}

	if resp := h.command(ClaudeCommand, "remove work"); resp.Error != nil {
		t.Fatalf("/claude remove work: %v", resp.Error.Message)
	}

	cfg, _ = accounts.Load(file)
	if len(cfg.Profiles) != 0 {
		t.Errorf("profiles = %v after remove", cfg.Profiles)
	}

	_, err = os.Stat(filepath.Join(home, ".claude-work"))
	if err != nil {
		t.Errorf("remove deleted the login directory: %v", err)
	}
}
