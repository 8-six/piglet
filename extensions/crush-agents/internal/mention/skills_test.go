package mention_test

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mention"
)

func testSkills() []mention.Skill {
	return []mention.Skill{
		{Name: "go-style", Description: "Go code style", Path: "/repo/.claude/skills/go-style/SKILL.md"},
		{Name: "explore", Description: "clashes with a mode", Path: "/x/SKILL.md"},
	}
}

func TestSkillCandidates(t *testing.T) {
	taken := []mention.Candidate{{Value: "@explore"}}

	got := mention.SkillCandidates(testSkills(), taken)
	if len(got) != 1 || got[0].Value != "@go-style" || !strings.HasPrefix(got[0].Description, "skill: ") {
		t.Errorf("candidates %+v", got)
	}
}

func TestSkillNote(t *testing.T) {
	note := mention.SkillNote("use @go-style and @explore here, also @missing",
		testSkills(), map[string]bool{"explore": true})

	if !strings.Contains(note, "/repo/.claude/skills/go-style/SKILL.md") {
		t.Errorf("note lacks the skill path:\n%s", note)
	}

	if strings.Contains(note, "clashes") || strings.Contains(note, "missing") {
		t.Errorf("note names an excluded or unknown skill:\n%s", note)
	}

	if mention.SkillNote("no mentions", testSkills(), nil) != "" {
		t.Error("note without mentions")
	}
}
