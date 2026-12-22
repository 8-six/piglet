package trufflecore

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

	items := skillItems([]skillInfo{{Name: "cargo"}, {Name: "go-style"}, {Name: "go"}, {Name: "rust"}}, "go")
	if len(items) != 3 || items[0].Value != "@go" || items[2].Value != "@cargo" || !isSkillItem(items[0]) {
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
