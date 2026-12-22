package ccsession

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func newSession(t *testing.T) (s *Session, claudeDir, project string) {
	t.Helper()

	claudeDir, project = t.TempDir(), t.TempDir()

	s, err := Create(Options{ProjectPath: project, ClaudeDir: claudeDir})
	if err != nil {
		t.Fatal(err)
	}

	return s, claudeDir, project
}

func TestCreate_DefaultsAndNothingOnDisk(t *testing.T) {
	_, err := Create(Options{})
	if err == nil {
		t.Error("a session with no project path was created")
	}

	s, claudeDir, project := newSession(t)
	if len(s.ID()) != 36 || s.Path() != SessionPath(claudeDir, project, s.ID()) || s.LastUUID() != "" {
		t.Errorf("session = %q %q %q", s.ID(), s.Path(), s.LastUUID())
	}

	if s.model != defaultModel || s.version != defaultVersion || s.gitBranch != defaultGitBranch {
		t.Errorf("defaults = %q %q %q", s.model, s.version, s.gitBranch)
	}

	_, err = os.Stat(s.Path())
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Create touched disk: %v", err)
	}
}

func TestDelete_RemovesFileAndCompanionDirectory(t *testing.T) {
	s, claudeDir, project := newSession(t)
	companion := strings.TrimSuffix(s.Path(), ".jsonl")

	err := s.AddUserMessage("hi")
	if err != nil {
		t.Fatal(err)
	}

	err = s.Save()
	if err != nil {
		t.Fatal(err)
	}

	err = os.Mkdir(companion, 0o750)
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		err = Delete(s.ID(), project, claudeDir)
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, p := range []string{s.Path(), companion} {
		_, err = os.Stat(p)
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still there", p)
		}
	}

	for _, id := range []string{"", "../x", `a\b`} {
		err = Delete(id, project, claudeDir)
		if err == nil {
			t.Errorf("Delete(%q) accepted", id)
		}
	}
}
