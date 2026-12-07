package crush

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush/internal/git"
	"github.com/8-six/pig-crush/extensions/crush/internal/stats"
)

func TestLivePath(t *testing.T) {
	if livePath("", "s.jsonl") != "" || livePath("/agent", "") != "" {
		t.Error("a missing input should give no path")
	}

	// The value frontend/sidebar TestPath pins: writer and reader must agree.
	want := "/agent/pig-crush/live/97b4892a2cfd3e40.json"
	if got := livePath("/agent", "/s/a.jsonl"); got != want {
		t.Errorf("livePath = %q, want %q", got, want)
	}
}

func TestWriteLiveMatchesTheSidebarReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live", "x.json")

	live := liveFile{
		UpdatedAt: 7,
		Quota:     json.RawMessage(`{"provider":"p","windows":[{"label":"5h","used":3}]}`),
		MCPs:      []mcpState{{Name: "fs", Tools: 4}},
		LSPs:      []lspState{{Name: "gopls", State: "ready", Errors: 2}},
		Skills:    []skillRef{{Name: "commit", Path: "/s/commit/SKILL.md"}},
		Todos:     []todoItem{{Content: "Ship", Status: "pending"}},
		Git:       &git.Status{State: "merge", Ahead: 1, Behind: 2, Stashes: 3, Conflicts: 4, Staged: 5},
		Stats:     &stats.File{Speeds: []float64{19.7}, Avg: 56.2, Out: 2700, CacheRead: 100, NewInput: 2, EndedAt: 9},
	}

	err := writeLive(path, live)
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path) //nolint:gosec // a temp file of the test
	if err != nil {
		t.Fatal(err)
	}

	var fields map[string]json.RawMessage

	err = json.Unmarshal(data, &fields)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"updatedAt", "quota", "mcps", "lsps", "skills", "todos", "git", "stats"} {
		if _, ok := fields[name]; !ok {
			t.Errorf("live file lacks %q: %s", name, data)
		}
	}

	var back liveFile

	err = json.Unmarshal(data, &back)

	wantSkill := skillRef{Name: "commit", Path: "/s/commit/SKILL.md"}

	if err != nil || len(back.Quota) == 0 || back.Skills[0] != wantSkill {
		t.Errorf("round trip = %+v, %v", back, err)
	}

	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("temp files left behind: %v", entries)
	}
}

func TestRelayedPagesAndPruneReportReachTheLiveFile(t *testing.T) {
	s := &state{tabs: map[string]settingsTab{
		"b": {ID: "b", Order: 2, raw: json.RawMessage(`{"id":"b","order":2}`)},
		"a": {ID: "a", Order: 2, raw: json.RawMessage(`{"id":"a","order":2}`)},
		"c": {ID: "c", Order: 1, raw: json.RawMessage(`{"id":"c","order":1}`)},
	}}

	data, err := json.Marshal(liveFile{Prune: json.RawMessage(`{"enabled":true}`), SettingsTabs: s.settingsTabs()})
	if err != nil {
		t.Fatal(err)
	}

	type page struct {
		ID string `json:"id"`
	}

	var got struct {
		Prune        map[string]any `json:"prune"`
		SettingsTabs []page         `json:"settingsTabs"`
	}

	err = json.Unmarshal(data, &got)
	if err != nil {
		t.Fatal(err)
	}

	ids := make([]string, 0, len(got.SettingsTabs))
	for _, p := range got.SettingsTabs {
		ids = append(ids, p.ID)
	}

	if got.Prune["enabled"] != any(true) || strings.Join(ids, ",") != "c,a,b" {
		t.Errorf("prune %v, pages %v", got.Prune, ids)
	}
}

type agentsReport struct {
	Mode string           `json:"mode"`
	Runs []map[string]any `json:"runs"`
}

func TestCheckpointsReportReachesTheLiveFile(t *testing.T) {
	data, err := json.Marshal(liveFile{Checkpoints: json.RawMessage(`{"enabled":true,"checkpoints":[{"id":2}]}`)})
	if err != nil {
		t.Fatal(err)
	}

	type report struct {
		Enabled     bool             `json:"enabled"`
		Checkpoints []map[string]any `json:"checkpoints"`
	}

	var got struct {
		Checkpoints report `json:"checkpoints"`
	}

	err = json.Unmarshal(data, &got)
	if err != nil {
		t.Fatal(err)
	}

	if !got.Checkpoints.Enabled || len(got.Checkpoints.Checkpoints) != 1 {
		t.Errorf("checkpoints = %+v", got.Checkpoints)
	}
}

func TestAgentsReportReachesTheLiveFile(t *testing.T) {
	data, err := json.Marshal(liveFile{Agents: json.RawMessage(`{"mode":"plan","runs":[{"id":"explore-1"}]}`)})
	if err != nil {
		t.Fatal(err)
	}

	var got struct {
		Agents agentsReport `json:"agents"`
	}

	err = json.Unmarshal(data, &got)
	if err != nil {
		t.Fatal(err)
	}

	if got.Agents.Mode != "plan" || len(got.Agents.Runs) != 1 {
		t.Errorf("agents = %+v", got.Agents)
	}
}

func TestClaudeStateReachesTheLiveFileAsItCame(t *testing.T) {
	state := `{"plan":"max","fast":true,"account":"work"}`

	data, err := json.Marshal(liveFile{Claude: json.RawMessage(state)})
	if err != nil {
		t.Fatal(err)
	}

	var got struct {
		Claude json.RawMessage `json:"claude"`
	}

	err = json.Unmarshal(data, &got)
	if err != nil {
		t.Fatal(err)
	}

	if string(got.Claude) != state {
		t.Errorf("claude = %s, want %s", got.Claude, state)
	}
}
