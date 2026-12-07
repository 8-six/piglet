package crushbase24

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// agentDir points the extension at a new agent directory and returns it.
func agentDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	info, err := json.Marshal(map[string]string{"agentDir": dir})
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("PIG_EXT_HOST_INFO", string(info))

	return dir
}

func TestExtensionRegistersTheDiscoveryHandler(t *testing.T) {
	agentDir(t)

	reg := hosttest.Serve(t, Extension()).Reg

	if len(reg.Tools) != 0 || len(reg.Commands) != 0 {
		t.Errorf("tools = %+v, commands = %+v, want none", reg.Tools, reg.Commands)
	}

	if len(reg.Handlers) != 1 || reg.Handlers[0].Event != sdk.EventResourcesDiscover {
		t.Errorf("handlers = %+v, want only %s", reg.Handlers, sdk.EventResourcesDiscover)
	}
}

func TestDiscoveryWritesTheThemesAndReturnsTheirPaths(t *testing.T) {
	dir := agentDir(t)
	h := hosttest.Serve(t, Extension())

	res := h.Event(sdk.EventResourcesDiscover, map[string]any{"reason": "startup"})
	if res.Error != nil {
		t.Fatalf("handler failed: %s", res.Error.Message)
	}

	var result struct {
		ThemePaths []string `json:"themePaths"`
	}

	err := json.Unmarshal(res.Result, &result)
	if err != nil {
		t.Fatal(err)
	}

	themes, _ := Themes()
	if len(result.ThemePaths) != len(themes) {
		t.Fatalf("returned %d theme paths, want %d", len(result.ThemePaths), len(themes))
	}

	for _, path := range []string{result.ThemePaths[0], filepath.Join(Dir(dir), indexFile)} {
		_, err = os.Stat(path)
		if err != nil {
			t.Errorf("the file the handler reports is missing: %v", err)
		}
	}

	for _, path := range result.ThemePaths {
		if filepath.Dir(path) != Dir(dir) {
			t.Fatalf("theme path %s is not in %s", path, Dir(dir))
		}
	}
}

func TestDiscoverySelectsTheConfiguredTheme(t *testing.T) {
	dir := agentDir(t)
	name := Prefix + "dracula"

	settings := `{"theme":"` + name + `"}`

	err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(settings), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	h := hosttest.Serve(t, Extension())
	h.Event(sdk.EventResourcesDiscover, map[string]any{"reason": "startup"})

	// The theme is applied from a goroutine, a moment after the handler returned.
	call := h.Read()
	if call.Type != "call" || call.Call.Method != "ui.setTheme" || !strings.Contains(string(call.Call.Args), name) {
		t.Fatalf("frame = %+v, want a ui.setTheme call for %s", call, name)
	}
}

func TestDiscoveryLeavesOtherThemesAlone(t *testing.T) {
	dir := agentDir(t)

	err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"theme":"dark"}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if got := configuredTheme(); got != "" {
		t.Errorf("configuredTheme = %q, want none for a theme this extension does not own", got)
	}
}
