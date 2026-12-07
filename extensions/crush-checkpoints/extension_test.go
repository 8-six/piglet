package crushcheckpoints

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestExtensionRegistersItsSurface(t *testing.T) {
	reg := hosttest.Serve(t, Extension()).Reg

	commands := make([]string, 0, len(reg.Commands))
	events := make([]string, 0, len(reg.Handlers))

	for _, c := range reg.Commands {
		commands = append(commands, c.Name)
	}

	for _, h := range reg.Handlers {
		events = append(events, h.Event)
	}

	slices.Sort(commands)
	slices.Sort(events)

	wantCommands := []string{RedoCommand, RestoreCommand, UndoCommand}
	slices.Sort(wantCommands)

	wantEvents := []string{
		sdk.EventAgentStart, sdk.EventInput, sdk.EventSessionStart, sdk.EventToolCall, sdk.EventToolResult,
	}
	slices.Sort(wantEvents)

	if !slices.Equal(commands, wantCommands) {
		t.Errorf("commands = %v, want %v", commands, wantCommands)
	}

	if !slices.Equal(events, wantEvents) {
		t.Errorf("events = %v, want %v", events, wantEvents)
	}
}

func TestUndoAndRedoRestoreTheFilesOfAPrompt(t *testing.T) {
	h := hosttest.Serve(t, Extension())
	file := filepath.Join(h.Cwd, "a.txt")

	err := os.WriteFile(file, []byte("before"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	fire(t, h, sdk.EventSessionStart, map[string]any{})
	fire(t, h, sdk.EventInput, map[string]any{"text": "change a"})
	fire(t, h, sdk.EventAgentStart, map[string]any{})

	call := map[string]any{"toolName": "edit", "toolCallId": "c1", "input": map[string]any{"path": "a.txt"}}
	fire(t, h, sdk.EventToolCall, call)

	err = os.WriteFile(file, []byte("after"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	fire(t, h, sdk.EventToolResult, call)

	if res := h.Command(UndoCommand, ""); res.Error != nil {
		t.Fatalf("undo: %v", res.Error.Message)
	}

	if got := readFile(t, file); got != "before" {
		t.Errorf("after undo the file holds %q, want %q", got, "before")
	}

	if res := h.Command(RedoCommand, ""); res.Error != nil {
		t.Fatalf("redo: %v", res.Error.Message)
	}

	if got := readFile(t, file); got != "after" {
		t.Errorf("after redo the file holds %q, want %q", got, "after")
	}
}

func TestUntrackedToolLeavesNoCheckpoint(t *testing.T) {
	h := hosttest.Serve(t, Extension())
	file := filepath.Join(h.Cwd, "a.txt")

	err := os.WriteFile(file, []byte("before"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	fire(t, h, sdk.EventSessionStart, map[string]any{})
	fire(t, h, sdk.EventAgentStart, map[string]any{})

	call := map[string]any{"toolName": "bash", "toolCallId": "c1", "input": map[string]any{"path": "a.txt"}}
	fire(t, h, sdk.EventToolCall, call)

	err = os.WriteFile(file, []byte("after"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	fire(t, h, sdk.EventToolResult, call)
	h.Command(UndoCommand, "")

	if got := readFile(t, file); got != "after" {
		t.Errorf("an untracked tool was undone: file holds %q", got)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path) //nolint:gosec // a test file
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

// fire dispatches an event and fails the test when the extension's handler answers with an error.
func fire(t *testing.T, h *hosttest.Host, name string, data map[string]any) {
	t.Helper()

	if res := h.Event(name, data); res.Error != nil {
		t.Fatalf("%s: %s", name, res.Error.Message)
	}
}
