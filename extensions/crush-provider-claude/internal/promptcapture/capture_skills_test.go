package promptcapture

import "testing"

func TestCollectPromptSkillsSkipsHiddenAndDuplicates(t *testing.T) {
	parent := &Capture{}
	parent.Skills = []map[string]any{
		{"filePath": "/a", "name": "a"},
		{"filePath": "/h", "disableModelInvocation": true},
	}

	child := &Capture{Inherited: []InheritedPrompt{{Parent: parent}}}
	child.Skills = []map[string]any{{"filePath": "/a", "name": "dup"}, {"filePath": "/b", "name": "b"}}

	got := collectPromptSkills(child)
	if len(got) != 2 || got[0]["name"] != "a" || got[1]["name"] != "b" {
		t.Fatalf("collectPromptSkills = %v, want a then b", got)
	}
}
