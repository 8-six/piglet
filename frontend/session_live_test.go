package frontend

import (
	"path/filepath"
	"testing"
)

func TestAgentDirFallsBackToTheEnvironment(t *testing.T) {
	t.Setenv("PIG_EXT_HOST_INFO", "")

	getenv := func(key string) string {
		if key == "PIG_CODING_AGENT_DIR" {
			return "/agent"
		}

		return ""
	}

	if got := agentDir(getenv); got != "/agent" {
		t.Errorf("agentDir = %q, want the environment's", got)
	}

	var l liveState
	if got := l.settingsPath(getenv); filepath.Dir(filepath.Dir(got)) != "/agent" {
		t.Errorf("settingsPath = %q, want a file under the agent dir", got)
	}

	if got := l.settingsPath(func(string) string { return "" }); got != "" {
		t.Errorf("settingsPath with no agent dir = %q, want none", got)
	}
}

func TestPruneAgingOnlyWithTheContextOverlayOpen(t *testing.T) {
	s := &session{}
	if s.pruneAging() {
		t.Error("cache age moves with the clock while no overlay shows it")
	}
}
