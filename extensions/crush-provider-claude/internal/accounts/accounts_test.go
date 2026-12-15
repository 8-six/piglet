package accounts

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestChoose(t *testing.T) {
	c := Config{
		Default:    "personal",
		Profiles:   map[string]string{"personal": "~/.claude", "work": "/w/.claude"},
		Workspaces: map[string]string{"/src/acme": "work", "/src/acme/oss": "personal"},
	}

	tests := []struct{ name, cwd, recorded, want string }{
		{"a workspace's profile", "/src/acme/api", "", "work"},
		{"the longest workspace wins", "/src/acme/oss/lib", "", "personal"},
		{"not inside a workspace", "/src/acmeish", "", "personal"},
		{"a recorded profile wins", "/src/acme", "personal", "personal"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, _ := c.Choose(tt.cwd, tt.recorded); got != tt.want {
				t.Errorf("Choose(%s, %q) = %q, want %q", tt.cwd, tt.recorded, got, tt.want)
			}
		})
	}

	if got, notice := c.Choose("/src/acme", "gone"); got != "work" || !strings.Contains(notice, `"gone"`) {
		t.Errorf("removed profile: %q, notice %q", got, notice)
	}

	if got, _ := (Config{}).Choose("/x", ""); got != "" {
		t.Errorf("no profiles chose %q", got)
	}
}

func TestDirExpandsTheHomeDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	c := Config{Profiles: map[string]string{"a": "~/.claude-a", "b": "/abs/.claude"}}

	if c.Dir("a") != filepath.Join(home, ".claude-a") || c.Dir("b") != "/abs/.claude" || c.Dir("none") != "" {
		t.Errorf("dirs = %q %q %q", c.Dir("a"), c.Dir("b"), c.Dir("none"))
	}
}

func TestNamesAreSorted(t *testing.T) {
	c := Config{Profiles: map[string]string{"work": "/w", "home": "/h", "alt": "/a"}}
	if got := c.Names(); !slices.Equal(got, []string{"alt", "home", "work"}) {
		t.Errorf("Names = %v", got)
	}
}

func TestRecordedIsTheLastEntryOfTheSession(t *testing.T) {
	entries := []map[string]any{
		{"type": "custom", "customType": EntryType, "data": map[string]any{"profile": "a"}},
		{"type": "message"},
		{"type": "custom", "customType": EntryType, "data": map[string]any{"profile": "b"}},
		{"type": "custom", "customType": "other", "data": map[string]any{"profile": "c"}},
	}

	if got := Recorded(entries); got != "b" {
		t.Errorf("Recorded = %q, want the last one", got)
	}

	if Recorded(nil) != "" {
		t.Error("an empty branch recorded a profile")
	}
}

func TestLoadOfAMissingOrEmptyFileIsEmpty(t *testing.T) {
	dir := t.TempDir()

	for name, content := range map[string]string{
		"missing.json": "", "empty.json": "  \n", "none.json": `{"provider":{}}`,
	} {
		path := filepath.Join(dir, name)
		if content != "" {
			err := os.WriteFile(path, []byte(content), 0o600)
			if err != nil {
				t.Fatal(err)
			}
		}

		c, err := Load(path)
		if err != nil || len(c.Profiles) != 0 {
			t.Errorf("%s: %+v, %v", name, c, err)
		}
	}

	bad := filepath.Join(dir, "bad.json")

	err := os.WriteFile(bad, []byte("{"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Load(bad)
	if err == nil || !strings.Contains(err.Error(), bad) {
		t.Errorf("a broken file gave %v", err)
	}
}

func TestSetWorkspaceKeepsOtherKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude.json")
	if err := os.WriteFile(
		path, []byte(`{"provider":{"fastMode":true},"accounts":{"profiles":{"work":"/w"}}}`), 0o600,
	); err != nil {
		t.Fatal(err)
	}

	err := SetWorkspace(path, path, "/src/x", "nope")
	if err == nil {
		t.Error("an unknown profile was accepted")
	}

	err = SetWorkspace(path, path, "/src/x", "work")
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // G304: the path comes from the session or the caller, not from untrusted input
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), `"fastMode": true`) {
		t.Errorf("provider settings lost:\n%s", data)
	}

	c, err := Load(path)
	if err != nil || c.Workspaces["/src/x"] != "work" {
		t.Errorf("workspace not saved: %+v %v", c, err)
	}

	err = SetWorkspace(path, path, "/src/x", "")
	if err != nil {
		t.Fatal(err)
	}

	if c, _ := Load(path); len(c.Workspaces) != 0 {
		t.Errorf("an empty name kept %v", c.Workspaces)
	}
}

func TestSetWorkspaceWritesTheNewFileAndLeavesTheSourceAlone(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "claude-bridge.json"), filepath.Join(dir, "pig-crush", "claude.json")
	original := `{"provider":{"webTools":false},"accounts":{"profiles":{"work":"/w"}}}`

	err := os.WriteFile(from, []byte(original), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = SetWorkspace(from, to, "/src/x", "work")
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // G304: the path comes from the session or the caller, not from untrusted input
	if got, _ := os.ReadFile(from); string(got) != original {
		t.Errorf("the source changed: %s", got)
	}

	//nolint:gosec // G304: the path comes from the session or the caller, not from untrusted input
	data, _ := os.ReadFile(to)
	if !strings.Contains(string(data), "webTools") {
		t.Errorf("the other keys did not come along: %s", data)
	}

	if c, _ := Load(to); c.Workspaces["/src/x"] != "work" {
		t.Errorf("workspace not saved: %+v", c)
	}

	info, err := os.Stat(to)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, %v", info.Mode(), err)
	}
}

func TestAddAndRemoveProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude.json")

	err := os.WriteFile(path, []byte(`{"provider":{"fastMode":true},"accounts":{"default":"home",`+
		`"profiles":{"home":"/h"},"workspaces":{"/src/a":"home","/src/b":"other"}}}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = AddProfile(path, path, "work", "/w")
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	err = AddProfile(path, path, "work", "/x")
	if !errors.Is(err, ErrAccountExists) {
		t.Errorf("adding work twice = %v, want ErrAccountExists", err)
	}

	dir, err := RemoveProfile(path, path, "home")
	if err != nil || dir != "/h" {
		t.Fatalf("remove = %q, %v", dir, err)
	}

	_, err = RemoveProfile(path, path, "home")
	if !errors.Is(err, ErrNoAccount) {
		t.Errorf("removing home twice = %v, want ErrNoAccount", err)
	}

	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if c.Profiles["work"] != "/w" || len(c.Profiles) != 1 || c.Default != "" {
		t.Errorf("profiles = %v, default = %q", c.Profiles, c.Default)
	}

	if _, ok := c.Workspaces["/src/a"]; ok || c.Workspaces["/src/b"] != "other" {
		t.Errorf("workspaces = %v, want only home's dropped", c.Workspaces)
	}

	//nolint:gosec // G304: the path comes from the session or the caller, not from untrusted input
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), `"fastMode": true`) {
		t.Errorf("provider settings lost:\n%s", data)
	}
}
