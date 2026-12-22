package accounts

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()

	err := os.WriteFile(path, []byte(body), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestLoad_MissingEmptyAndBroken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude.json")

	for _, body := range []string{"", "  \n", "{}"} {
		writeFile(t, path, body)

		c, err := Load(path)
		if err != nil || len(c.Profiles) != 0 {
			t.Errorf("Load(%q) = %+v, %v; want an empty config", body, c, err)
		}
	}

	c, err := Load(path + ".none")
	if err != nil || len(c.Profiles) != 0 {
		t.Errorf("Load of a missing file = %+v, %v", c, err)
	}

	for _, body := range []string{"{", `{"accounts": 3}`} {
		writeFile(t, path, body)

		_, err = Load(path)
		if err == nil {
			t.Errorf("Load(%q) accepted a broken file", body)
		}
	}
}

func TestConfig_Choose(t *testing.T) {
	c := Config{
		Default:    "home",
		Profiles:   map[string]string{"home": "/a", "work": "/b", "deep": "/c"},
		Workspaces: map[string]string{"/src": "work", "/src/app": "deep", "/other": "gone"},
	}

	tests := []struct {
		cwd, recorded, want string
		notice              bool
	}{
		{cwd: "/x", want: "home"},
		{cwd: "/src", want: "work"},
		{cwd: "/src/lib", want: "work"},
		{cwd: "/src/app/pkg", want: "deep"},
		{cwd: "/srcery", want: "home"},
		{cwd: "/other", want: "home"},
		{cwd: "/src", recorded: "deep", want: "deep"},
		{cwd: "/src", recorded: "gone", want: "work", notice: true},
		{cwd: "/x", recorded: "gone", want: "home", notice: true},
	}
	for _, tt := range tests {
		got, notice := c.Choose(tt.cwd, tt.recorded)
		if got != tt.want || (notice != "") != tt.notice {
			t.Errorf("Choose(%q, %q) = %q, %q; want %q", tt.cwd, tt.recorded, got, notice, tt.want)
		}
	}

	name, _ := Config{}.Choose("/x", "")
	if name != "" {
		t.Errorf("empty config chose %q", name)
	}
}

func TestConfig_NamesAndDir(t *testing.T) {
	t.Setenv("HOME", "/home/u")

	c := Config{Profiles: map[string]string{"b": "~/.claude-b", "a": "/abs"}}
	if got := c.Names(); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Names = %v", got)
	}

	for name, want := range map[string]string{"a": "/abs", "b": "/home/u/.claude-b", "none": ""} {
		if got := c.Dir(name); got != want {
			t.Errorf("Dir(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestRecorded_LastAccountEntryWins(t *testing.T) {
	entry := func(name string) map[string]any {
		return map[string]any{"type": "custom", "customType": EntryType, "data": map[string]any{"profile": name}}
	}
	entries := []map[string]any{entry("old"), {"type": "message"}, entry("new"), {"type": "custom", "customType": "x"}}

	if got := Recorded(entries); got != "new" {
		t.Errorf("Recorded = %q", got)
	}

	if got := Recorded(nil); got != "" {
		t.Errorf("Recorded(nil) = %q", got)
	}
}

func TestSetWorkspace_AddRemoveKeepOtherKeys(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "legacy.json"), filepath.Join(dir, "new", "claude.json")
	writeFile(t, from, `{"provider": {"plan": "max"}}`)

	err := AddProfile(from, to, "work", "/w")
	if err != nil {
		t.Fatal(err)
	}

	err = AddProfile(to, to, "work", "/w2")
	if !errors.Is(err, ErrAccountExists) {
		t.Errorf("second add = %v", err)
	}

	err = SetWorkspace(to, to, "/src", "nope")
	if !errors.Is(err, ErrNoAccount) {
		t.Errorf("unknown account = %v", err)
	}

	err = SetWorkspace(to, to, "/src", "work")
	if err != nil {
		t.Fatal(err)
	}

	c, err := Load(to)
	if err != nil || c.Workspaces["/src"] != "work" {
		t.Fatalf("after set: %+v, %v", c, err)
	}

	err = SetWorkspace(to, to, "/src", "")
	if err != nil {
		t.Fatal(err)
	}

	c, _ = Load(to)
	doc, _ := readObject(to)

	if len(c.Workspaces) != 0 || doc["provider"] == nil {
		t.Errorf("after clear: %+v, keys %v", c, doc)
	}
}

func TestRemoveProfile_ForgetsWorkspacesAndDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude.json")
	writeFile(t, path, `{"accounts": {"default": "work", "profiles": {"work": "/w", "home": "/h"},
		"workspaces": {"/a": "work", "/b": "home"}}}`)

	dir, err := RemoveProfile(path, path, "work")
	if err != nil || dir != "/w" {
		t.Fatalf("RemoveProfile = %q, %v", dir, err)
	}

	c, _ := Load(path)
	if c.Default != "" || len(c.Profiles) != 1 || len(c.Workspaces) != 1 || c.Workspaces["/b"] != "home" {
		t.Errorf("left = %+v", c)
	}

	_, err = RemoveProfile(path, path, "work")
	if !errors.Is(err, ErrNoAccount) {
		t.Errorf("second remove = %v", err)
	}
}
