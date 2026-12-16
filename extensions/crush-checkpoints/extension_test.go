package crushcheckpoints

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-checkpoints/internal/store"
)

func writeJSON(t *testing.T, path, text string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, []byte(text), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestConfigDefaultsAndWorkspaceEnabledOverride(t *testing.T) {
	base := t.TempDir()
	agent, work := filepath.Join(base, "agent"), filepath.Join(base, "work")

	cfg, err := loadConfig(agent, work)
	if err != nil {
		t.Fatal(err)
	}

	if !cfg.Enabled || strings.Join(cfg.Tools, ",") != "edit,write" {
		t.Fatalf("defaults = %+v", cfg)
	}

	writeJSON(t, globalPath(agent),
		`{"enabled":false,"tools":["edit"],"bash":false,"bashMaxFiles":50000,"bashMaxBytes":9999}`)
	writeJSON(t, projectPath(work), `{"enabled":true,"tools":["write"],"bash":true}`)

	cfg, err = loadConfig(agent, work)
	if err != nil {
		t.Fatal(err)
	}

	if !cfg.Enabled || strings.Join(cfg.Tools, ",") != "edit" {
		t.Fatalf("merged config = %+v", cfg)
	}

	writeJSON(t, projectPath(work), `{"enabled":false}`)

	cfg, err = loadConfig(agent, work)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Enabled || strings.Join(cfg.Tools, ",") != "edit" {
		t.Fatalf("workspace override = %+v", cfg)
	}
}

func TestSettingsPageHasOnlyEnabledAndTools(t *testing.T) {
	page := settingsPage("/agent/checkpoints.json")
	fields := make(map[string]TabField)

	for _, group := range page.Groups {
		for _, f := range group.Fields {
			fields[f.Key] = f
		}
	}

	if len(fields) != 2 {
		t.Fatalf("fields = %+v; want enabled and tools", fields)
	}

	enabled := fields["enabled"]

	defaultOn, ok := enabled.Default.(bool)
	if enabled.Type != typeBool || !ok || !defaultOn {
		t.Fatalf("enabled = %+v", enabled)
	}

	tools := fields["tools"]

	defaults, ok := tools.Default.([]string)
	if tools.Type != typeList || !ok || strings.Join(defaults, ",") != "edit,write" {
		t.Fatalf("tools = %+v", tools)
	}

	if strings.Contains(strings.ToLower(page.Note), "bash") {
		t.Fatalf("note = %q", page.Note)
	}
}

//nolint:cyclop // fixture writes a file and checks the report
func TestReportOfEditFilesHasNoToolOrSkippedFields(t *testing.T) {
	base := t.TempDir()
	root, dir := filepath.Join(base, "work"), filepath.Join(base, "store")

	err := os.MkdirAll(root, 0o750)
	if err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(dir, root)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = st.Close() })

	path := filepath.Join(root, "note.txt")

	err = os.WriteFile(path, []byte("v0\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	st.Begin("prompt")

	turn, err := st.Before(path)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, []byte("v1\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = st.After(turn, path)
	if err != nil {
		t.Fatal(err)
	}

	report := reportOf(st.Summary(), true, defaultConfig().Tools, root)
	if len(report.Checkpoints) != 1 || len(report.Checkpoints[0].Files) != 1 {
		t.Fatalf("report = %+v", report)
	}

	file := report.Checkpoints[0].Files[0]
	if file.Path != "note.txt" || file.Change != string(store.Modified) || file.Size != 3 {
		t.Fatalf("file = %+v", file)
	}

	body, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(body), `"tool"`) || strings.Contains(string(body), `"skipped"`) {
		t.Fatalf("report JSON = %s", body)
	}
}
