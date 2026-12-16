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

//nolint:cyclop // config defaults and overrides table-like checks
func TestConfigDefaultsOverridesAndClamp(t *testing.T) {
	base := t.TempDir()
	agent, work := filepath.Join(base, "agent"), filepath.Join(base, "work")

	cfg, err := loadConfig(agent, work)
	if err != nil {
		t.Fatal(err)
	}

	if !cfg.Enabled || !cfg.Bash || cfg.BashMaxFiles != 4000 || cfg.BashMaxBytes != 64 ||
		strings.Join(cfg.Tools, ",") != "edit,write" {
		t.Fatalf("defaults = %+v", cfg)
	}

	writeJSON(t, globalPath(agent),
		`{"enabled":false,"tools":["edit"],"bash":false,"bashMaxFiles":50000,"bashMaxBytes":9999}`)
	writeJSON(t, projectPath(work),
		`{"enabled":true,"bash":true,"tools":["write"],"bashMaxFiles":5,"bashMaxBytes":7}`)

	cfg, err = loadConfig(agent, work)
	if err != nil {
		t.Fatal(err)
	}

	if !cfg.Enabled || !cfg.Bash || cfg.BashMaxFiles != maxBashMaxFiles || cfg.BashMaxBytes != maxBashMaxBytes ||
		strings.Join(cfg.Tools, ",") != "edit" {
		t.Fatalf("merged run = %+v", cfg)
	}

	writeJSON(t, projectPath(work), `{"bash":false}`)

	cfg, err = loadConfig(agent, work)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Bash || cfg.Enabled || cfg.BashMaxFiles != maxBashMaxFiles || cfg.BashMaxBytes != maxBashMaxBytes {
		t.Fatalf("workspace override = %+v", cfg)
	}
}

//nolint:cyclop // checks every setting row in the page
func TestSettingsPageRows(t *testing.T) {
	page := settingsPage("/agent/checkpoints.json")
	fields := make(map[string]TabField)

	for _, group := range page.Groups {
		for _, f := range group.Fields {
			fields[f.Key] = f
		}
	}

	for _, key := range []string{"enabled", "tools", bashTool, "bashMaxFiles", "bashMaxBytes"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("missing setting %s in %+v", key, fields)
		}
	}

	on, ok := fields[bashTool].Default.(bool)
	if fields[bashTool].Type != typeBool || !ok || !on {
		t.Fatalf("bash = %+v", fields[bashTool])
	}

	files := fields["bashMaxFiles"]
	if files.Type != typeInt || files.Min != 1 || files.Max != maxBashMaxFiles || files.Default != 4000 {
		t.Fatalf("bashMaxFiles = %+v", files)
	}

	bytes := fields["bashMaxBytes"]
	if bytes.Type != typeInt || bytes.Min != 1 || bytes.Max != maxBashMaxBytes || bytes.Default != 64 {
		t.Fatalf("bashMaxBytes = %+v", bytes)
	}

	if !strings.Contains(page.Note, "bash tracking") {
		t.Fatalf("note = %q", page.Note)
	}
}

func openCheckpointStore(t *testing.T) (st *store.Store, root, blobs string) {
	t.Helper()

	base := t.TempDir()
	root, dir := filepath.Join(base, "work"), filepath.Join(base, "store")

	err := os.MkdirAll(root, 0o750)
	if err != nil {
		t.Fatal(err)
	}

	st, err = store.Open(dir, root)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = st.Close() })

	return st, root, filepath.Join(dir, "blobs")
}

func writeWorkFile(t *testing.T, path, data string) {
	t.Helper()

	err := os.WriteFile(path, []byte(data), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func endBlobs(t *testing.T, dir string) int {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	return len(entries)
}

//nolint:gocognit,cyclop,funlen // attribution, parallel ids and blob counts
func TestBashCallAttributionAndParallelIDs(t *testing.T) {
	c := &checkpoints{}
	cfg := defaultConfig()

	st, root, blobs := openCheckpointStore(t)
	path := filepath.Join(root, "f.txt")
	writeWorkFile(t, path, "v0\n")
	st.Begin("first")

	if warn := c.beginBash(st, cfg, "call-1"); warn != "" {
		t.Fatalf("beginBash warning = %q", warn)
	}

	st.Begin("second")
	writeWorkFile(t, path, "v1\n")

	err := c.finishBash("call-1")
	if err != nil {
		t.Fatal(err)
	}

	sum := st.Summary()
	if len(sum.Turns) != 1 || sum.Turns[0].Label != "first" || len(sum.Turns[0].Files) != 1 {
		t.Fatalf("turns = %+v; want the pinned first turn", sum.Turns)
	}

	if sum.Turns[0].Files[0].Tool != bashTool || sum.Turns[0].Files[0].Change != store.Modified {
		t.Fatalf("file = %+v", sum.Turns[0].Files[0])
	}

	if c.pendingBash() != 0 {
		t.Fatalf("pending bash calls left: %d", c.pendingBash())
	}

	err = c.finishBash("call-1")
	if err != nil {
		t.Fatalf("second finish = %v", err)
	}

	if endBlobs(t, blobs) != 2 {
		t.Fatalf("blobs = %d; want 2", endBlobs(t, blobs))
	}

	st2, root2, blobs2 := openCheckpointStore(t)
	st2.Begin("parallel")

	for _, id := range []string{"a", "b"} {
		if warn := c.beginBash(st2, cfg, id); warn != "" {
			t.Fatalf("beginBash(%s) = %q", id, warn)
		}
	}

	writeWorkFile(t, filepath.Join(root2, "f.txt"), "v1\n")

	for _, id := range []string{"a", "b"} {
		err := c.finishBash(id)
		if err != nil {
			t.Fatalf("finishBash(%s) = %v", id, err)
		}
	}

	if len(st2.Summary().Turns) != 1 || len(st2.Summary().Turns[0].Files) != 1 {
		t.Fatalf("parallel turns = %+v", st2.Summary().Turns)
	}

	if endBlobs(t, blobs2) != 1 {
		t.Fatalf("parallel blobs = %d; want 1", endBlobs(t, blobs2))
	}
}

func (c *checkpoints) pendingBash() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return len(c.bashCalls)
}

//nolint:cyclop // background dedupe and baseline limit
func TestBashBackgroundSkipsAndBaselineLimit(t *testing.T) {
	c := &checkpoints{}
	cfg := defaultConfig()

	st, _, blobs := openCheckpointStore(t)
	st.Begin("prompt")

	for range 2 {
		c.backgroundBash(st)
	}

	sum := st.Summary()
	if len(sum.Turns) != 1 || len(sum.Turns[0].Skipped) != 1 {
		t.Fatalf("background turns = %+v", sum.Turns)
	}

	skip := sum.Turns[0].Skipped[0]
	if skip.Path != bashTool || skip.Tool != bashTool || skip.Reason != backgroundSkipReason {
		t.Fatalf("background skip = %+v", skip)
	}

	st2, root2, blobs2 := openCheckpointStore(t)
	writeWorkFile(t, filepath.Join(root2, "a.txt"), "a")
	writeWorkFile(t, filepath.Join(root2, "b.txt"), "b")
	st2.Begin("prompt")

	limited := cfg
	limited.BashMaxFiles = 1

	warn := c.beginBash(st2, limited, "call-large")
	if !strings.Contains(warn, baselineLimitReason) {
		t.Fatalf("limit warning = %q", warn)
	}

	sum = st2.Summary()
	if len(sum.Turns) != 1 || len(sum.Turns[0].Skipped) != 1 ||
		sum.Turns[0].Skipped[0].Reason != baselineLimitReason || sum.Turns[0].Skipped[0].Tool != bashTool {
		t.Fatalf("limit turns = %+v", sum.Turns)
	}

	if endBlobs(t, blobs) != 0 || endBlobs(t, blobs2) != 0 {
		t.Fatal("limit or background left blobs")
	}
}

func TestBashCancelledCallDropsBaselineAndBlobs(t *testing.T) {
	c := &checkpoints{}
	cfg := defaultConfig()

	st, root, blobs := openCheckpointStore(t)
	writeWorkFile(t, filepath.Join(root, "f.txt"), "v0\n")
	st.Begin("prompt")

	if warn := c.beginBash(st, cfg, "call-cancel"); warn != "" {
		t.Fatalf("beginBash warning = %q", warn)
	}

	writeWorkFile(t, filepath.Join(root, "f.txt"), "v1\n")
	c.dropBash()

	if c.pendingBash() != 0 {
		t.Fatalf("pending bash calls left: %d", c.pendingBash())
	}

	if endBlobs(t, blobs) != 0 {
		t.Fatalf("blobs after drop = %d; want 0", endBlobs(t, blobs))
	}

	if len(st.Summary().Turns) != 0 {
		t.Fatalf("dropped baseline recorded a turn: %+v", st.Summary().Turns)
	}

	err := c.finishBash("call-cancel")
	if err != nil {
		t.Fatalf("finish after drop = %v", err)
	}
}

func TestReportIncludesBashTool(t *testing.T) {
	st, root, _ := openCheckpointStore(t)
	path := filepath.Join(root, "f.txt")
	writeWorkFile(t, path, "v0\n")
	st.Begin("prompt")

	turn := st.TurnID()

	base, err := st.Baseline(0, 0)
	if err != nil {
		t.Fatal(err)
	}

	writeWorkFile(t, path, "v1\n")

	err = st.Diff(turn, base, bashTool)
	if err != nil {
		t.Fatal(err)
	}

	err = st.Skip(turn, bashTool, bashTool, backgroundSkipReason)
	if err != nil {
		t.Fatal(err)
	}

	report := reportOf(st.Summary(), true, defaultConfig().Tools, root)
	if len(report.Checkpoints) != 1 || len(report.Checkpoints[0].Files) != 1 {
		t.Fatalf("report = %+v", report)
	}

	cp := report.Checkpoints[0]
	if cp.Files[0].Tool != bashTool || len(cp.Skipped) != 1 || cp.Skipped[0].Tool != bashTool ||
		cp.Skipped[0].Reason != backgroundSkipReason {
		t.Fatalf("checkpoint = %+v", cp)
	}

	body, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(body), `"tool":"bash"`) {
		t.Fatalf("report JSON = %s", body)
	}
}
