package sidebar

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
)

func TestLiveReadsGitFromJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.json")
	writeLive(t, path, `{"git":{"state":"merge","behind":1,"ahead":2,"stashes":3,"conflicts":4,"staged":5,`+
		`"unstaged":6,"untracked":7}}`)

	var reader Reader

	live, _ := reader.Read(path)
	want := Git{State: "merge", Behind: 1, Ahead: 2, Stashes: 3, Conflicts: 4, Staged: 5, Unstaged: 6, Untracked: 7}

	if live.Git == nil || *live.Git != want {
		t.Errorf("git = %+v, want %+v", live.Git, want)
	}
}

func TestSkillAcceptsNameOrObject(t *testing.T) {
	var live Live

	err := json.Unmarshal([]byte(`{"skills":["plain",{"name":"full","path":"/s/full/SKILL.md"}]}`), &live)
	if err != nil {
		t.Fatal(err)
	}

	want := []Skill{{Name: "plain"}, {Name: "full", Path: "/s/full/SKILL.md"}}
	if !slices.Equal(live.Skills, want) {
		t.Errorf("skills = %v, want %v", live.Skills, want)
	}
}

// The crush extension writes this exact text (extensions/crush TestModelFileJSONFormat).
func TestLiveDecodesModels(t *testing.T) {
	text := `{"models":{"current":"anthropic/opus","thinking":"high","levels":["off","high"],` +
		`"available":[{"provider":"anthropic","id":"opus","name":"Opus","reasoning":true}],"pinned":["anthropic/opus"]}}`

	var live Live

	err := json.Unmarshal([]byte(text), &live)
	if err != nil {
		t.Fatal(err)
	}

	got := live.Models
	if got == nil || got.Current != "anthropic/opus" || got.Thinking != "high" || len(got.Levels) != 2 ||
		len(got.Available) != 1 || got.Available[0].Name != "Opus" || !got.Available[0].Reasoning ||
		len(got.Pinned) != 1 {
		t.Errorf("decoded models = %+v", got)
	}
}
