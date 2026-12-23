package piglincore

import (
	"encoding/json"
	"os"
	"testing"
)

func TestWriteLive_ReplacesTheFile(t *testing.T) {
	t.Parallel()

	path := livePath(t.TempDir(), "/s.jsonl")
	if livePath("", "/s.jsonl") != "" || path == "" {
		t.Fatal("a live path needs both inputs")
	}

	err := writeLive(path, []byte(`{"updatedAt":0,"systemPrompt":"p"}`))
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path) //nolint:gosec // a file the test wrote
	if err != nil {
		t.Fatal(err)
	}

	var live liveFile

	err = json.Unmarshal(data, &live)
	if err != nil || live.SystemPrompt != "p" || live.UpdatedAt == 0 {
		t.Errorf("live = %+v, %v", live, err)
	}
}
