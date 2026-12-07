package crushcheckpoints

import (
	"encoding/json"
	"testing"
)

// The frontend reads these keys from the live file's "checkpoints" object; renaming one breaks it.
func TestReportKeys(t *testing.T) {
	data, err := json.Marshal(Report{Checkpoints: []Checkpoint{{Files: []CheckpointFile{{}}}}})
	if err != nil {
		t.Fatal(err)
	}

	var top struct {
		Checkpoints []map[string]any `json:"checkpoints"`
	}

	err = json.Unmarshal(data, &top)
	if err != nil {
		t.Fatal(err)
	}

	var report map[string]any

	err = json.Unmarshal(data, &report)
	if err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{"enabled", "tools", "checkpoints", "undone", "size"} {
		if _, ok := report[key]; !ok {
			t.Errorf("report misses %q", key)
		}
	}

	for _, key := range []string{"id", "label", "time", "size", "files"} {
		if _, ok := top.Checkpoints[0][key]; !ok {
			t.Errorf("checkpoint misses %q", key)
		}
	}
}
