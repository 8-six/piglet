package trace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDigestIsAShortStableHashOfTheContent(t *testing.T) {
	a, b := Digest(map[string]any{"x": 1}), Digest(map[string]any{"x": 1})
	if a != b || len(a) != 16 || a == Digest(map[string]any{"x": 2}) {
		t.Errorf("digests %q %q", a, b)
	}
}

func TestMessagesKeepRoleDigestAndSizeButNoContent(t *testing.T) {
	got := Messages([]map[string]any{{"role": "user", "content": "secret text"}, {"content": "x"}})

	if len(got) != 2 || got[0]["role"] != "user" || got[1]["role"] != "" {
		t.Fatalf("messages = %v", got)
	}

	if got[0]["bytes"] != len(`{"content":"secret text","role":"user"}`) || got[0]["digest"] == "" {
		t.Errorf("projection = %v", got[0])
	}

	data, _ := json.Marshal(got)
	if strings.Contains(string(data), "secret text") {
		t.Errorf("the content leaked: %s", data)
	}
}

// The recorder starts once per process, so the whole life of a trace is one test.
func TestTraceRecordsShapesOnlyAndIsOffWithoutItsDirectory(t *testing.T) {
	t.Setenv(EnvDir, "")

	if Enabled() {
		t.Fatal("enabled without a directory")
	}

	Event("ignored", map[string]any{"a": 1}) // returns at its first line

	dir := t.TempDir()
	t.Setenv(EnvDir, dir)

	if !Enabled() {
		t.Fatal("not enabled with a directory")
	}

	Event("input", map[string]any{"messages": Messages([]map[string]any{{"role": "user", "content": "secret text"}})})
	Event("usage", map[string]any{"tokens": 3})

	events, _ := filepath.Glob(filepath.Join(dir, "run-*", "events.jsonl"))
	manifests, _ := filepath.Glob(filepath.Join(dir, "run-*", "manifest.json"))

	if len(events) != 1 || len(manifests) != 1 {
		t.Fatalf("events %v, manifests %v", events, manifests)
	}

	data, _ := os.ReadFile(events[0])

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"type":"input"`) || strings.Contains(string(data), "secret text") {
		t.Errorf("events %s", data)
	}

	var second map[string]any
	if err := json.Unmarshal(
		[]byte(lines[1]), &second,
	); err != nil || second["seq"] != float64(2) || second["tokens"] != float64(3) {
		t.Errorf("second record %v, %v", second, err)
	}

	info, err := os.Stat(events[0])
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("events file mode %v, %v: it must be private", info.Mode(), err)
	}
}
