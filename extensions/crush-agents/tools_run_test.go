package crushagents

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/worktree"
)

func TestStartedTextTellsTheModelNotToPoll(t *testing.T) {
	tests := []struct {
		name string
		snap subagent.Snapshot
		want []string
	}{
		{"plain", subagent.Snapshot{}, []string{"Started subagent one (explore)", "do not poll"}},
		{
			"worktree",
			subagent.Snapshot{Worktree: &worktree.Worktree{Path: "/tmp/wt", Branch: "pig/one"}},
			[]string{"works in /tmp/wt on branch pig/one"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := startedText("one", "explore", tt.snap)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("text = %q, want %q", got, want)
				}
			}
		})
	}
}

func TestSpawnToolHidesTheWorktreeParameterWhenDisabled(t *testing.T) {
	a := newAgents()
	tool := spawnTool(a)

	if tool.Name != subagent.ToolAgent {
		t.Errorf("name = %q", tool.Name)
	}

	properties, ok := tool.Parameters["properties"].(map[string]any)
	if !ok {
		t.Fatalf("parameters = %v", tool.Parameters)
	}

	if _, present := properties["worktree"]; present != a.settingsNow().WorktreesEnabled() {
		t.Errorf("worktree parameter present = %v with worktrees enabled = %v",
			present, a.settingsNow().WorktreesEnabled())
	}

	if properties["prompt"] == nil {
		t.Error("run tool has no prompt parameter")
	}
}
