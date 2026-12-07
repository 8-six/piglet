package crushagents

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// TestSettingsPage checks the page the frontend draws: the file it edits, unique keys, known types and defaults inside
// their bounds.
func TestSettingsPage(t *testing.T) {
	page := settingsPage("/agent/pig-crush/agents.json")

	if page.ID != "crush-agents" || page.File != filepath.Join("/agent", "pig-crush", "agents.json") {
		t.Fatalf("page = %s %s", page.ID, page.File)
	}

	seen := checkSettingsFields(t, page)

	for _, key := range []string{
		"defaultMode", "cycleKey", "subagents.maxConcurrent", "subagents.maxDepth", "subagents.defaultMaxTurns",
		"subagents.graceTurns", "subagents.background", "subagents.keepFinished", "worktrees.enabled", "worktrees.default",
	} {
		if !seen[key] {
			t.Errorf("no field for %s", key)
		}
	}

	data, err := json.Marshal(page)
	if err != nil || !strings.Contains(string(data), `"groups"`) {
		t.Errorf("marshal: %s %v", data, err)
	}
}

func checkSettingsFields(t *testing.T, page Tab) map[string]bool {
	t.Helper()

	seen := map[string]bool{}

	for _, g := range page.Groups {
		for _, f := range g.Fields {
			checkSettingsField(t, f, seen)
		}
	}

	return seen
}

func checkSettingsField(t *testing.T, f TabField, seen map[string]bool) {
	t.Helper()

	if seen[f.Key] {
		t.Errorf("%s listed twice", f.Key)
	}

	seen[f.Key] = true

	if f.Help == "" || f.Label == "" {
		t.Errorf("%s has no label or help", f.Key)
	}

	switch f.Type {
	case typeBool, typeString:
	case typeInt:
		n, ok := f.Default.(int)
		if !ok {
			t.Errorf("%s: default %v is not an integer", f.Key, f.Default)

			return
		}

		if n < f.Min || (f.Max > 0 && n > f.Max) {
			t.Errorf("%s: default %v outside %d..%d", f.Key, f.Default, f.Min, f.Max)
		}
	default:
		t.Errorf("%s: type %q", f.Key, f.Type)
	}
}
