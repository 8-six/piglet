package chat

import (
	"strconv"
	"strings"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/style"
)

// A frame of the working animation in a session of 500 prompts, each with a tool call of 4 KB, when no message changed.
func BenchmarkChat_AnimationFrame(b *testing.B) {
	c := &Chat{palette: style.Palette{style.FgMoreSubtle: "#808080", style.Text: "#f0f0f0", style.TextMuted: "#a0a0a0"}}
	output := strings.Repeat("a line of tool output\n", 180)

	add := func(id string, node fe.Node) {
		c.Apply(fe.Op{Kind: fe.Insert, Index: len(c.entries), ID: id, Node: node})
	}

	c.SetFooter(fe.Footer{Provider: "openai", Model: "gpt"})

	for i := range 500 {
		n := strconv.Itoa(i)
		usage := &fe.TurnUsage{Input: 1000, Output: 100, Duration: time.Second}

		add("u"+n, fe.MarkdownText{Role: fe.RoleUser, Text: "look at " + n})
		add("t"+n, fe.ToolCard{
			Name: toolRead, Status: fe.ToolDone, Arguments: map[string]any{"path": n}, Output: output,
		})
		add("a"+n, fe.AssistantTurn{
			TurnUsage: usage, Timestamp: time.Now(), Parts: []fe.AssistantPart{{Markdown: &fe.MarkdownText{Text: "Read " + n}}},
		})
	}

	c.Render(120, 40)

	for i := 0; b.Loop(); i++ {
		c.SetSpinner(strconv.Itoa(i % 2))
		c.Render(120, 40)
	}
}
