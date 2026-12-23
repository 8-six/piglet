package appdir_test

import (
	"path/filepath"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/appdir"
)

func setHome(t *testing.T) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)

	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(name, "")
	}

	return home
}

func TestDirs_DivideTheFilesOfPiglin(t *testing.T) {
	home := setHome(t)
	t.Setenv("XDG_STATE_HOME", "/state")
	t.Setenv("XDG_CACHE_HOME", "relative")

	agentDir := filepath.Join(home, ".config", "piglin")

	for want, got := range map[string]string{
		filepath.Join(home, ".local/share/piglin/pig-x"): appdir.Data(agentDir, "pig-x"),
		"/state/piglin/pig-x":                            appdir.State(agentDir, "pig-x"),
		filepath.Join(home, ".cache/piglin/pig-x"):       appdir.Cache(agentDir, "pig-x"),
	} {
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestDirs_StayInAnyOtherAgentDirectory(t *testing.T) {
	home := setHome(t)

	for _, agentDir := range []string{filepath.Join(home, ".pig", "agent"), "/elsewhere", ""} {
		want := filepath.Join(agentDir, "pig-x")

		for _, dir := range []func(string, string) string{appdir.Data, appdir.State, appdir.Cache} {
			if got := dir(agentDir, "pig-x"); got != want {
				t.Errorf("in %q: got %s, want %s", agentDir, got, want)
			}
		}
	}
}
