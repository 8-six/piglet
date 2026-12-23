package chat

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestChat_TurnsKeepTheirModel(t *testing.T) {
	c := &Chat{}

	for _, model := range []string{"first", "second"} {
		c.SetFooter(fe.Footer{Provider: "p", Model: model})
		c.Apply(fe.Op{Kind: fe.Insert, ID: "u" + model, Index: len(c.entries), Node: fe.MarkdownText{
			Role: fe.RoleUser, Text: plainWord,
		}})
		c.Apply(fe.Op{Kind: fe.Insert, ID: model, Index: len(c.entries), Node: fe.AssistantTurn{
			TurnUsage: &fe.TurnUsage{Output: 1},
		}})
	}

	text := plainText(c.Render(80, 40))
	for _, name := range []string{"p/first", "p/second"} {
		if strings.Count(text, name) != 1 {
			t.Errorf("%s is not in the footers once:\n%s", name, text)
		}
	}
}
