package sidebar

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/quota"
)

func TestContentSections(t *testing.T) {
	in := Input{
		Footer: fe.Footer{
			SessionName: "Fix bug", Cwd: "~/work", GitBranch: "main", Model: "faux-1", ThinkingLevel: "xhigh",
		},
		Live: Live{
			Quota:  &quota.Data{Provider: "p", Windows: []quota.Window{{Label: "5h", Used: 3}}},
			LSPs:   []LSP{{Name: "gopls", State: "ready", Errors: 2}},
			MCPs:   []MCP{{Name: "fs", Tools: 4}},
			Skills: []Skill{{Name: "commit"}},
			Stats:  &Stats{Speeds: []float64{19.7}, Avg: 56.2, CacheRead: 100, NewInput: 2},
			Tasks: []Task{
				{Content: "Plan", Status: "completed"},
				{Content: "Write tests", Status: "in_progress", ActiveForm: "Writing tests"},
				{Content: "Ship", Status: "pending"},
			},
		},
	}

	text := strings.Join(plain(content(palette(), in, 29)), "\n")

	order := []string{
		"main", "~/work", "CONTEXT", "SPEED", "CACHE", "$0.00",
		"LSPs ─", "gopls", "× 2", "MCPs ─", "4 tools", "Skills ─", "▲ commit",
		"To-do ─", "✓ Plan", "→ Writing tests", "• Ship",
	}
	last := -1

	for _, want := range order {
		at := strings.Index(text, want)
		if at <= last {
			t.Fatalf("%q missing or out of order in:\n%s", want, text)
		}

		last = at
	}

	if strings.Contains(text, "Plan usage ─") {
		t.Error("plan usage remains in the sidebar")
	}

	if strings.Contains(text, "Fix bug") {
		t.Error("the sidebar shows the session name")
	}

	if strings.Contains(text, "Modified Files") {
		t.Error("the sidebar lists modified files")
	}
}

func TestContentEmptySections(t *testing.T) {
	lines := plain(content(palette(), Input{}, 29))
	text := strings.Join(lines, "\n")

	if strings.Contains(text, "Plan usage") || strings.Contains(text, "To-do") {
		t.Error("plan usage or the to-do list shows without data")
	}

	if got := strings.Count(text, none); got != 3 {
		t.Errorf("None shown %d times, want 3 (LSPs, MCPs, Skills):\n%s", got, text)
	}
}
