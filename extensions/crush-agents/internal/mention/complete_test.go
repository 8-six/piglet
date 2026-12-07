package mention_test

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mention"
)

func TestMentionCompletion(t *testing.T) {
	prefix, start, ok := mention.Prefix("ask @exp", 8)
	if !ok || prefix != "@exp" || start != 4 {
		t.Fatalf("%q %d %v", prefix, start, ok)
	}

	if _, _, ok := mention.Prefix("mail me@x", 9); ok {
		t.Error("email address treated as a mention")
	}

	candidates := []mention.Candidate{{Value: "@explore-3"}, {Value: "@explore"}, {Value: "@general"}}
	if got := mention.Filter(candidates, "@EXP"); len(got) != 2 {
		t.Errorf("filter: %+v", got)
	}

	c := mention.Apply([]string{"ask @exp now"}, 0, 8, "@explore-3", "@exp")
	if c.Lines[0] != "ask @explore-3  now" || c.CursorCol != 15 {
		t.Errorf("apply: %+v", c)
	}
}
