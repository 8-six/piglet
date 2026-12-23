package chat

import (
	"strings"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestChat_TurnsKeepTheirModel(t *testing.T) {
	c := &Chat{}

	for _, model := range []string{"first", "second"} {
		c.SetFooter(fe.Footer{Provider: "p", Model: model})
		c.Apply(fe.Op{Kind: fe.Insert, ID: "u" + model, Index: len(c.entries), Node: fe.MarkdownText{
			Role: fe.RoleUser, Text: plainWord,
		}})
		c.Apply(fe.Op{Kind: fe.Insert, ID: model, Index: len(c.entries), Node: fe.AssistantTurn{Streaming: true}})
		c.Apply(fe.Op{Kind: fe.Update, ID: model, Node: ended(model)})
	}

	c.Apply(fe.Op{Kind: fe.Remove, ID: "second"}) // a reload makes the nodes again
	c.Apply(fe.Op{Kind: fe.Insert, ID: "again", Index: len(c.entries), Node: ended("second")})
	c.Apply(fe.Op{Kind: fe.Insert, ID: "u", Index: len(c.entries), Node: fe.MarkdownText{
		Role: fe.RoleUser, Text: plainWord,
	}})
	c.Apply(fe.Op{Kind: fe.Insert, ID: "old", Index: len(c.entries), Node: ended("resumed")})

	text := plainText(c.Render(80, 40))
	for _, name := range []string{"p / first", "p / second"} {
		if strings.Count(text, name) != 1 {
			t.Errorf("%s is not in the footers once:\n%s", name, text)
		}
	}

	c.Apply(fe.Op{Kind: fe.Insert, ID: "quick", Index: len(c.entries), Node: fe.AssistantTurn{
		Timestamp: time.Now(), TurnUsage: &fe.TurnUsage{},
	}})

	if c.modelOf("quick", "").Name != "second" {
		t.Error("a turn that came whole has no model")
	}

	if c.modelOf("old", "m-resumed") != (Model{}) {
		t.Error("a stored turn got the current model")
	}
}

func ended(name string) fe.AssistantTurn {
	return fe.AssistantTurn{MessageID: "m-" + name, TurnUsage: &fe.TurnUsage{Output: 1}}
}
