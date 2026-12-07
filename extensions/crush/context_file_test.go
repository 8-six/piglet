package crush

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush/internal/stats"
)

func sampleReport() report {
	return report{
		Model: "m", Window: 200_000, Used: 20_000, Known: true,
		Prompt: prompt{
			text: strings.Repeat("x", 4_000),
			tools: []tool{
				{Name: "read", Source: "builtin", Tokens: 100, Active: true},
				{Name: "mcp__a__b", Tokens: 50, Active: true, MCP: true},
			},
			files: []item{{title: "AGENTS.md", text: "rules", tokens: 200}}, memory: 200,
		},
	}
}

func category(f *contextFile, id string) *contextCategory {
	for i := range f.Categories {
		if f.Categories[i].ID == id {
			return &f.Categories[i]
		}
	}

	return nil
}

func TestBuildContextCategories(t *testing.T) {
	branch := []sdk.BranchEntry{
		{Type: "message", Role: roleUser, Content: strings.Repeat("u", 400)},
		{
			Type: "message", Role: stats.RoleAssistant, Content: "ok",
			ToolCalls: []sdk.ToolCallInfo{{Name: "read", Args: `{"path":"a"}`}},
		},
		{Type: "message", Role: roleToolResult, ToolName: "read", Content: strings.Repeat("r", 4_000)},
		{Type: "message", Role: roleToolResult, ToolName: "bash", Content: strings.Repeat("b", 400)},
	}

	f := buildContext(sampleReport(), branch)

	want := []string{catSystem, catInstructions, catBuiltin, catCustom, catUser, catAssistant, catCalls, catOutput}
	for _, id := range want {
		if category(f, id) == nil {
			t.Errorf("category %s missing", id)
		}
	}

	if category(f, catCompacted) != nil {
		t.Error("no compaction, yet a compacted category")
	}

	sum := 0
	for _, c := range f.Categories {
		sum += c.Tokens
	}

	if d := sum - f.Used; d < -len(f.Categories) || d > len(f.Categories) {
		t.Errorf("categories sum to %d, PiG says %d", sum, f.Used)
	}

	out := category(f, catOutput)
	if out == nil || len(out.Children) != 2 || out.Children[0].Label != "read" {
		t.Errorf("tool output children = %+v", out)
	}

	if f.Buffer != defaultReserve {
		t.Errorf("buffer = %d, want %d", f.Buffer, defaultReserve)
	}
}

func TestBuildContextWithoutPiGCount(t *testing.T) {
	r := sampleReport()
	r.Known, r.Used = false, 0

	f := buildContext(r, []sdk.BranchEntry{{Role: roleUser, Content: strings.Repeat("u", 400)}})
	if !f.Estimated || f.Used <= 0 {
		t.Errorf("used = %d estimated = %v", f.Used, f.Estimated)
	}
}

func TestContextJSONPinsTheFrontend(t *testing.T) {
	// frontend/contextview.Data reads the same keys; each side pins its own copy.
	f := contextFile{
		Model: "m", Window: 10, Used: 4, Buffer: 1,
		Categories: []contextCategory{{
			ID: "user", Label: "User messages", Tokens: 4,
			Children: []contextChild{{Label: "read", Tokens: 2}},
			Preview:  []contextItem{{Title: "t", Tokens: 3, Excerpt: "e"}},
		}},
	}

	want := `{"model":"m","window":10,"used":4,"buffer":1,"categories":[{"id":"user","label":"User messages",` +
		`"tokens":4,"children":[{"label":"read","tokens":2}],"preview":[{"title":"t","tokens":3,"excerpt":"e"}]}]}`

	got, err := json.Marshal(f)
	if err != nil || string(got) != want {
		t.Errorf("json = %s, %v\nwant %s", got, err, want)
	}
}

func TestBuildContextKeepsRoomForTheNextCompaction(t *testing.T) {
	big := sampleReport()
	if got := buildContext(big, nil).Buffer; got != defaultReserve {
		t.Errorf("buffer = %d, want PiG's reserve %d", got, defaultReserve)
	}

	small := sampleReport()
	small.Window = 800

	if got := buildContext(small, nil).Buffer; got != 100 {
		t.Errorf("buffer of a small window = %d, want an eighth, 100", got)
	}

	if got := buildContext(report{}, nil).Buffer; got != 0 {
		t.Errorf("buffer without a window = %d", got)
	}
}
