package crush

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRefreshGitNowOutsideARepositoryChangesNothing(t *testing.T) {
	var s state

	s.refreshGitNow(t.Context(), t.TempDir())

	if s.git != nil {
		t.Errorf("git = %+v outside a repository", s.git)
	}
}

func TestRefreshGitNowRepublishesTheLiveFileWhenTheStatusChanges(t *testing.T) {
	_, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}

	repo := t.TempDir()

	//nolint:gosec // repo is a test directory
	out, err := exec.CommandContext(t.Context(), "git", "-C", repo, "init", "-q").CombinedOutput()
	if err != nil {
		t.Skipf("git init: %v: %s", err, out)
	}

	err = os.WriteFile(filepath.Join(repo, "a.txt"), []byte("x"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	var s state

	live := filepath.Join(t.TempDir(), "live.json")

	s.mu.Lock()
	err = s.publish(live, liveFile{})
	s.mu.Unlock()

	if err != nil {
		t.Fatal(err)
	}

	s.refreshGitNow(t.Context(), repo)

	data, err := os.ReadFile(live) //nolint:gosec // live is in the test directory
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(data), `"untracked":1`) {
		t.Errorf("live file = %s, want the untracked file", data)
	}

	before := s.lastBytes

	s.refreshGitNow(t.Context(), repo)

	if string(s.lastBytes) != string(before) {
		t.Error("an unchanged status republished the file")
	}
}

func TestRefreshGitWithoutAWatcherDoesNotBlock(t *testing.T) {
	var s state

	s.refreshGit()

	s.kick = make(chan struct{}, 1)
	s.refreshGit()
	s.refreshGit() // the second ask finds the slot full and returns

	if len(s.kick) != 1 {
		t.Errorf("queued asks = %d, want 1", len(s.kick))
	}
}

func TestRemoveStopsTheWatcherAndDeletesTheLiveFile(t *testing.T) {
	var s state

	live := filepath.Join(t.TempDir(), "live.json")

	s.mu.Lock()
	err := s.publish(live, liveFile{})
	s.mu.Unlock()

	if err != nil {
		t.Fatal(err)
	}

	stopped := false
	s.stopGit = func() { stopped = true }

	s.remove()

	_, err = os.Stat(live)
	if !stopped || !os.IsNotExist(err) || s.path != "" {
		t.Errorf("stopped %v, stat err %v, path %q", stopped, err, s.path)
	}
}
