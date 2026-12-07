package crushbash

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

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

// textResult is the text a tool answered with.
func textResult(t *testing.T, res *hosttest.Response) string {
	t.Helper()

	if res.Error != nil {
		t.Fatalf("tool failed: %s", res.Error.Message)
	}

	var result struct {
		Content string `json:"content"`
	}

	err := json.Unmarshal(res.Result, &result)
	if err != nil {
		var text string

		err = json.Unmarshal(res.Result, &text)
		if err != nil {
			t.Fatalf("result = %s: %v", res.Result, err)
		}

		return text
	}

	return result.Content
}

func TestExtensionRegistersItsSurface(t *testing.T) {
	agentDir(t)

	reg := hosttest.Serve(t, Extension()).Reg

	if reg.Name != "crush-bg-tasks" {
		t.Errorf("name = %q", reg.Name)
	}

	if len(reg.Tools) != 1 || reg.Tools[0].Name != bashName {
		t.Fatalf("tools = %+v, want only %s", reg.Tools, bashName)
	}

	if _, ok := reg.Tools[0].Parameters["properties"].(map[string]any)["background"]; !ok {
		t.Errorf("bash parameters = %v, want a background flag", reg.Tools[0].Parameters)
	}

	if len(reg.Commands) != 1 || reg.Commands[0].Name != "bg" {
		t.Errorf("commands = %+v, want only bg", reg.Commands)
	}

	if len(reg.Shortcuts) != 1 || reg.Shortcuts[0].Key != "ctrl+shift+b" {
		t.Errorf("shortcuts = %+v, want only ctrl+shift+b", reg.Shortcuts)
	}

	for _, event := range []string{sdk.EventSessionStart, sdk.EventSessionShutdown} {
		if len(reg.HandlerIDs(event)) == 0 {
			t.Errorf("no handler for %s", event)
		}
	}
}

func TestSessionStartAnnouncesTheSettingsPage(t *testing.T) {
	agentDir(t)

	h := hosttest.Serve(t, Extension())

	if res := h.Event(sdk.EventSessionStart, map[string]any{"reason": "startup"}); res.Error != nil {
		t.Fatalf("handler failed: %s", res.Error.Message)
	}

	var page Tab

	for _, call := range h.Called("events.emit") {
		var args struct {
			Channel string `json:"channel"`
			JSON    Tab    `json:"json"`
		}

		err := json.Unmarshal(call.Args, &args)
		if err != nil {
			t.Fatal(err)
		}

		if args.Channel == "pig-crush:settings" {
			page = args.JSON
		}
	}

	if page.ID != "crush-bg-tasks" || len(page.Groups) != 1 || len(page.Groups[0].Fields) != 3 {
		t.Fatalf("announced page = %+v, want the background tasks page", page)
	}
}

func TestSessionStartRemovesOldLogsOnly(t *testing.T) {
	dir := agentDir(t)
	logs := filepath.Join(dir, "pig-crush", "bash")

	err := os.MkdirAll(logs, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	fresh, stale := filepath.Join(logs, "fresh.log"), filepath.Join(logs, "stale.log")
	for _, path := range []string{fresh, stale} {
		err = os.WriteFile(path, []byte("x"), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	past := time.Now().Add(-25 * time.Hour)

	err = os.Chtimes(stale, past, past)
	if err != nil {
		t.Fatal(err)
	}

	hosttest.Serve(t, Extension()).Event(sdk.EventSessionStart, map[string]any{"reason": "startup"})

	_, err = os.Stat(fresh)
	if err != nil {
		t.Errorf("a recent log was removed: %v", err)
	}

	_, err = os.Stat(stale)
	if !os.IsNotExist(err) {
		t.Errorf("a log older than a day remains: %v", err)
	}
}
