package piglincore

import (
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestAtToken_TakesOnlyAWordThatStartsWithAt(t *testing.T) {
	t.Parallel()

	if token, start, ok := atToken("run @go", 7); !ok || token != "@go" || start != 4 {
		t.Errorf("atToken = %q %d %v", token, start, ok)
	}

	for _, line := range []string{"mail@example", "@go now", "plain"} {
		if _, _, ok := atToken(line, len(line)); ok {
			t.Errorf("%q has no @ word at its end", line)
		}
	}
}

func TestSkillItems_PutsPrefixMatchesFirst(t *testing.T) {
	t.Parallel()

	skills := []skillInfo{{Name: "cargo"}, {Name: "go-style"}, {Name: "go"}, {Name: "rust"}}

	items := skillItems(skills, "go")
	if len(items) != 3 || items[0].Value != "@go" || items[2].Value != "@cargo" || !isSkillItem(skills, items[0]) {
		t.Errorf("items = %+v", items)
	}
}

func TestApplySkill_MovesTheCommandToTheStart(t *testing.T) {
	t.Parallel()

	item := sdk.AutocompleteItem{Value: "@go", Label: "@go"}

	got := applySkill([]string{"/skill:old fix @g"}, 0, 17, item)
	if strings.Join(got.Lines, "\n") != "/skill:go fix " || got.CursorCol != len("/skill:go fix ") {
		t.Errorf("completion = %+v", got)
	}
}

func TestSkillItem_LeavesTheMentionsOfOthers(t *testing.T) {
	t.Parallel()

	skills := []skillInfo{{Name: "deploy", Description: "Ship it"}}
	mode := sdk.AutocompleteItem{Value: "@explore", Label: "@explore", Description: "subagent mode: Searches"}
	twin := sdk.AutocompleteItem{Value: "@deploy", Label: "@deploy", Description: "skill: Ship it"}

	if isSkillItem(skills, mode) {
		t.Error("a subagent mode was taken for a skill")
	}

	got := withoutSkills([]sdk.AutocompleteItem{mode, twin}, skillItems(skills, ""))
	if len(got) != 1 || got[0].Value != mode.Value {
		t.Errorf("items = %+v", got)
	}
}
