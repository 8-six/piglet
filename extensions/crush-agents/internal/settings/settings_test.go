package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMergesAndIgnoresPermission(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "agents.json")
	project := filepath.Join(dir, "crush-agents.json")

	err := os.WriteFile(global, []byte(`{
		"defaultMode": "plan",
		"cycleKey": "alt+a",
		"subagents": {"maxConcurrent": 3},
		"permission": {"bash": "deny"}
	}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(project, []byte(`{
		"cycleKey": "alt+b",
		"subagents": {"background": false}
	}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	got, err := Load(global, project)
	if err != nil {
		t.Fatal(err)
	}

	if got.DefaultMode != "plan" || got.CycleKey != "alt+b" {
		t.Fatalf("merged settings = %+v", got)
	}

	if got.Subagents.MaxConcurrent != 3 || got.Subagents.Background == nil || *got.Subagents.Background {
		t.Fatalf("merged subagents = %+v", got.Subagents)
	}

	err = os.WriteFile(global, []byte(`{`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Load(global)
	if err == nil {
		t.Fatal("malformed settings should return an error")
	}
}
