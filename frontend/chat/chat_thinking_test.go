package chat

import (
	"strings"
	"testing"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func thinkingTurn(t fe.Thinking, usage *fe.TurnUsage) fe.AssistantTurn {
	return fe.AssistantTurn{Parts: []fe.AssistantPart{{Thinking: &t}}, TurnUsage: usage}
}

func TestHiddenThinkingIsOneLabel(t *testing.T) {
	var c Chat

	rows := c.thinkingLines("t", fe.Thinking{Text: "secret", Hidden: true}, 40)
	if text := plain(rows); strings.TrimSpace(text) != "Thinking..." {
		t.Errorf("rows = %q", text)
	}
}

func TestLongThinkingCollapsesToItsLastLinesUntilToggled(t *testing.T) {
	var c Chat

	text := make([]string, 30)
	for i := range text {
		text[i] = "thought " + strings.Repeat("x", i%3)
	}

	text[29] = "the end"
	c.Apply(fe.Op{Kind: fe.Insert, ID: "a", Node: thinkingTurn(fe.Thinking{Text: strings.Join(text, "\n\n")}, nil)})

	collapsed := plain(c.Render(60, 200))
	if !strings.Contains(collapsed, "lines hidden") || !strings.Contains(collapsed, "the end") {
		t.Errorf("collapsed thinking: %q", collapsed)
	}

	c.Toggle("a")

	if full := plain(c.Render(60, 200)); strings.Contains(full, "lines hidden") {
		t.Errorf("expanded thinking still hides lines: %q", full)
	}
}

func TestThoughtFooterNamesTheDurationOfAFinishedThought(t *testing.T) {
	var c Chat

	usage := &fe.TurnUsage{Duration: 12 * time.Second}

	c.Apply(fe.Op{Kind: fe.Insert, ID: "a", Node: thinkingTurn(fe.Thinking{Text: "hmm"}, usage)})

	if text := plain(c.Render(60, 20)); !strings.Contains(text, "Thought for 12s") {
		t.Errorf("rows = %q", text)
	}

	c.Apply(fe.Op{Kind: fe.Update, ID: "a", Node: thinkingTurn(fe.Thinking{Text: "hmm", Streaming: true}, usage)})

	if text := plain(c.Render(60, 20)); strings.Contains(text, "Thought for") {
		t.Errorf("a streaming thought has a duration: %q", text)
	}
}

func TestThinkingIsPlainMarkdown(t *testing.T) {
	var c Chat

	got := strings.Join(c.plainMarkdown(60, "First **check** the `parser`.\n\n- one\n- two"), "\n")

	if strings.Contains(got, "**") || !strings.Contains(got, "check") {
		t.Errorf("emphasis marks stay or the word is lost:\n%s", got)
	}

	if !strings.Contains(got, "• one") && !strings.Contains(got, "* one") && !strings.Contains(got, "- one") {
		t.Errorf("the list is not laid out:\n%s", got)
	}

	if strings.Contains(got, "\x1b[") {
		t.Errorf("the reasoning keeps Markdown colours: %q", got)
	}
}

func TestEncryptedReasoningTokensAreNotShown(t *testing.T) {
	token := "rt1.0." + strings.Repeat("QmFzZTY0+/=", 8)
	usage := &fe.TurnUsage{Duration: 3 * time.Second}

	tests := []struct {
		name     string
		thinking fe.Thinking
		want     string
		absent   []string
	}{
		{name: "token only", thinking: fe.Thinking{Text: token}, absent: []string{"rt1.0", "Thought for", "Thinking..."}},
		{name: "token while streaming", thinking: fe.Thinking{Text: token, Streaming: true}, want: "Thinking..."},
		{name: "text and token", thinking: fe.Thinking{Text: "weigh the clause\n\n" + token}, want: "weigh the clause"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var c Chat

			c.Apply(fe.Op{Kind: fe.Insert, ID: "a", Node: thinkingTurn(tt.thinking, usage)})

			text := plain(c.Render(60, 40))
			if tt.want != "" && !strings.Contains(text, tt.want) {
				t.Errorf("rows = %q, want %q", text, tt.want)
			}

			for _, bad := range append(tt.absent, "rt1.0", "QmFz") {
				if strings.Contains(text, bad) {
					t.Errorf("rows = %q, want no %q", text, bad)
				}
			}
		})
	}
}
