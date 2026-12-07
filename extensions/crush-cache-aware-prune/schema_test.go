package crushcacheawareprune

import (
	"encoding/json"
	"testing"
)

// The frontend reads these keys from the live file's "prune" object; renaming one breaks it.
func TestReportKeys(t *testing.T) {
	data, err := json.Marshal(Report{})
	if err != nil {
		t.Fatal(err)
	}

	var top map[string]any

	err = json.Unmarshal(data, &top)
	if err != nil {
		t.Fatal(err)
	}

	keys := []string{
		"enabled", "paused", "profile", "cache", "applied", "pending", "decision", "requests", "cap", "compress",
	}

	for _, key := range keys {
		if _, ok := top[key]; !ok {
			t.Errorf("missing %q", key)
		}
	}
}
