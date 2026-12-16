package crush

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

const sessionFile = "/sessions/one.jsonl"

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

// session serves the extension in a host whose session has a file and a model, and returns the host and the live file
// path of that session.
func session(t *testing.T, opts hosttest.Options) (h *hosttest.Host, live string) {
	t.Helper()

	return sessionAt(t, opts, sessionFile)
}

// sessionAt is session for a current session whose file is file.
func sessionAt(t *testing.T, opts hosttest.Options, file string) (h *hosttest.Host, live string) {
	t.Helper()

	dir := agentDir(t)

	if opts.State == nil {
		opts.State = map[string]any{}
	}

	opts.State["session"] = map[string]any{"sessionId": "s1", "sessionFile": file}
	opts.State["model"] = map[string]any{
		"id": "opus", "name": "Opus", "provider": "anthropic", "contextWindow": 4000,
		"cost": map[string]any{"input": 3, "output": 15, "cacheRead": 0.3, "cacheWrite": 3.75},
	}

	return hosttest.ServeWith(t, Extension(), opts), livePath(dir, file)
}

// readLive is the live file as the frontend reads it.
func readLive(t *testing.T, path string) liveFile {
	t.Helper()

	data, err := os.ReadFile(path) //nolint:gosec // a file of this test
	if err != nil {
		t.Fatalf("the live file is not there: %v", err)
	}

	var live liveFile

	err = json.Unmarshal(data, &live)
	if err != nil {
		t.Fatal(err)
	}

	return live
}

func TestExtensionRegistersItsSurface(t *testing.T) {
	agentDir(t)

	reg := hosttest.Serve(t, Extension()).Reg

	if reg.Name != "crush" {
		t.Errorf("name = %q, want crush: the frontend and the settings key on it", reg.Name)
	}

	commands := make([]string, 0, len(reg.Commands))
	shortcuts := make([]string, 0, len(reg.Shortcuts))
	events := make([]string, 0, len(reg.Handlers))

	for _, c := range reg.Commands {
		commands = append(commands, c.Name)
	}

	for _, s := range reg.Shortcuts {
		shortcuts = append(shortcuts, s.Key)
	}

	for _, h := range reg.Handlers {
		events = append(events, h.Event)
	}

	slices.Sort(commands)
	slices.Sort(shortcuts)
	slices.Sort(events)

	wantEvents := []string{
		sdk.EventAgentEnd, sdk.EventMessageEnd, sdk.EventMessageStart, sdk.EventMessageUpdate, sdk.EventModelSelect,
		sdk.EventSessionCompact, sdk.EventSessionShutdown, sdk.EventSessionStart, sdk.EventThinkingLevelSelect,
		sdk.EventToolResult, sdk.EventTurnEnd,
	}
	slices.Sort(wantEvents)

	want := []string{
		"agents", "checkpoints", "context", "cost", "prompts", "pruned", "quota", "sessions", "todo", "tools",
	}
	if !slices.Equal(commands, want) {
		t.Errorf("commands = %v, want %v", commands, want)
	}

	if want := []string{"ctrl+,"}; !slices.Equal(shortcuts, want) {
		t.Errorf("shortcuts = %v, want %v", shortcuts, want)
	}

	if !slices.Equal(events, wantEvents) {
		t.Errorf("events = %v, want %v", events, wantEvents)
	}
}
