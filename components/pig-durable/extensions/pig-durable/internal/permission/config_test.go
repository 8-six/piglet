package permission

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_PathAndStates(t *testing.T) {
	dir := t.TempDir()
	wantPath := filepath.Join(dir, "pig-agents", policyFile)

	if got := Path(dir); got != wantPath {
		t.Fatalf("Path = %q; want %q", got, wantPath)
	}

	cfg, err := Load(filepath.Join(dir, "missing.json"))
	if err != nil || cfg.Enabled || len(cfg.Policy.Rules) != 0 {
		t.Fatalf("missing file = %+v, %v; want zero config", cfg, err)
	}

	disabled := writeConfig(t, filepath.Join(dir, "disabled.json"),
		`{"enabled":false,"yoloMode":true,"permission":{"bash":"deny"}}`)
	if got := decide(disabled, toolBash, shellInput("rm -rf x")).Action; got != Allow {
		t.Fatalf("disabled file = %s; want allow", got)
	}

	for _, raw := range []string{`{`, `{"permission":{"bash":"maybe"}}`, `{"permission":{"bash":[]}}`} {
		path := filepath.Join(t.TempDir(), "broken.json")

		err = os.WriteFile(path, []byte(raw), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		_, err = Load(path)
		if err == nil {
			t.Fatalf("Load(%s) succeeded; want an error", raw)
		}
	}
}
