package crush

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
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

	limits := []planLimit{{ID: "5h", Label: "5h", Group: "session", Utilization: 3}}
	live := liveFile{
		UpdatedAt: 7,
		Usage:     &planUsage{Provider: "anthropic", Limits: limits},
		MCPs:      []mcpState{{Name: "fs", Tools: 4}},
		LSPs:      []lspState{{Name: "gopls", State: "ready", Errors: 2}},
		Skills:    []skillRef{{Name: "commit", Path: "/s/commit/SKILL.md"}},
		Todos:     []todoItem{{Content: "Ship", Status: "pending"}},
		Git:       &gitStatus{State: "merge", Ahead: 1, Behind: 2, Stashes: 3, Conflicts: 4, Staged: 5},
		Stats:     &statsFile{Speeds: []float64{19.7}, Avg: 56.2, Out: 2700, CacheRead: 100, NewInput: 2, EndedAt: 9},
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

	for _, name := range []string{"updatedAt", "usage", "mcps", "lsps", "skills", "todos", "git", "stats"} {
		if _, ok := fields[name]; !ok {
			t.Errorf("live file lacks %q: %s", name, data)
		}
	}

	var back liveFile

	err = json.Unmarshal(data, &back)

	wantSkill := skillRef{Name: "commit", Path: "/s/commit/SKILL.md"}

	if err != nil || back.Usage.Limits[0].Utilization != 3 || back.Skills[0] != wantSkill {
		t.Errorf("round trip = %+v, %v", back, err)
	}

	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("temp files left behind: %v", entries)
	}
}

func TestMCPs(t *testing.T) {
	p := prompt{tools: []tool{
		{Name: "mcp__fs__read", Active: true, MCP: true},
		{Name: "mcp__fs__write", Active: true, MCP: true},
		{Name: "mcp__fs__off", MCP: true},
		{Name: "mcp__git__log", Active: true, MCP: true},
		{Name: "read", Active: true},
	}}

	got := p.mcps()
	if len(got) != 2 || got[0] != (mcpState{"fs", 2}) || got[1] != (mcpState{"git", 1}) {
		t.Errorf("mcps = %+v", got)
	}
}
