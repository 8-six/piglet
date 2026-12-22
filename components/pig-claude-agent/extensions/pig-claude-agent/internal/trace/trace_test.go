package trace

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestEvent_WritesOnlyWhenEnabled(t *testing.T) {
	t.Setenv(EnvDir, "")

	if Enabled() {
		t.Fatal("enabled with no directory")
	}

	Event("ignored", nil)

	// The recorder is opened once per process; start a new one for this run.
	reset := func() { once, rec = sync.Once{}, nil }
	reset()
	t.Cleanup(reset)

	root := t.TempDir()
	t.Setenv(EnvDir, root)
	Event("call", map[string]any{"n": 1})
	Event("done", nil)

	files, err := filepath.Glob(filepath.Join(root, "run-*", "events.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("event files = %v, %v", files, err)
	}

	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"type":"call"`) || !strings.Contains(lines[1], `"seq":2`) {
		t.Errorf("events:\n%s", data)
	}
}

func TestMessages_CarryNoContent(t *testing.T) {
	got := Messages([]map[string]any{{"role": "user", "content": "secret words"}})

	if len(got) != 1 || got[0]["role"] != "user" || len(got[0]) != 3 {
		t.Fatalf("projection = %v", got)
	}

	if d, _ := got[0]["digest"].(string); len(d) != 16 || d != Digest(map[string]any{
		"role": "user", "content": "secret words",
	}) {
		t.Errorf("digest = %q", d)
	}
}
