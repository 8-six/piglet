package mention

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
)

func TestPrefix_NeedsABoundaryBeforeTheAt(t *testing.T) {
	for _, tt := range []struct {
		line   string
		col    int
		prefix string
		ok     bool
	}{
		{"@ab", 3, "@ab", true},
		{"é (@a", 99, "@a", true},
		{"x@a", 3, "", false},
		{"abc", 3, "", false},
		{"@a b", 4, "", false},
	} {
		prefix, _, ok := Prefix(tt.line, tt.col)
		if prefix != tt.prefix || ok != tt.ok {
			t.Errorf("Prefix(%q) = %q, %v", tt.line, prefix, ok)
		}
	}
}

func TestApply_CountsUTF16Units(t *testing.T) {
	got := Apply([]string{"😀 @a z"}, 0, 5, "@alpha", "@a")
	if got.Lines[0] != "😀 @alpha  z" || got.CursorCol != 10 {
		t.Errorf("completion = %+v", got)
	}

	if f := Filter([]Candidate{{Value: "@Abc"}, {Value: "@x"}}, "@a"); len(f) != 1 {
		t.Errorf("Filter = %v", f)
	}
}

func TestNames_DedupesAndTrimsDots(t *testing.T) {
	got := Names("@a, (@b.) @A mail@x.com")
	if !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Names = %v", got)
	}
}

func TestNote_DescribesRunsAndModes(t *testing.T) {
	now := time.Unix(100, 0)
	runs := []subagent.Snapshot{
		{ID: "r1", Mode: "m", Status: subagent.Running, Description: "d", SessionFile: "/s"},
		{ID: "r2", Status: subagent.Done, Ended: time.Unix(40, 0)},
	}

	got := Note("@R1 @r2 @explore @nobody", runs, []mode.Mode{{Name: "Explore", Description: "looks"}}, now)

	wanted := []string{`action=steer id="r1"`, `path="/s"`, "1m0s ago", `resume="r2"`, `subagent_type="Explore"`}
	for _, want := range wanted {
		if !strings.Contains(got, want) {
			t.Errorf("note lacks %q:\n%s", want, got)
		}
	}

	if Note("@nobody", runs, nil, now) != "" {
		t.Error("an unknown name gave a note")
	}
}

func TestSkillNote_SkipsTakenAndExcludedNames(t *testing.T) {
	skills := []Skill{{Name: "go", Path: "/p"}, {Name: "Go"}, {Name: "x"}}

	got := SkillCandidates(skills, []Candidate{{Value: "@X"}})
	if len(got) != 1 || got[0].Value != "@go" {
		t.Errorf("candidates = %v", got)
	}

	if note := SkillNote("@go @x", skills[:1], nil); !strings.Contains(note, "read /p") {
		t.Errorf("note = %q", note)
	}

	if SkillNote("@go", skills[:1], map[string]bool{"go": true}) != "" {
		t.Error("an excluded name gave a note")
	}
}
