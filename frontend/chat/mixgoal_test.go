package chat

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

const continuation = "Goal: Ship it\nStatus: active\nTurns: 1/20\nTokens: 1500/200000\n\n" +
	goalPromptLead + " When it is, call the goal tool."

func TestParseGoalPrompt(t *testing.T) {
	got, ok := parseGoalPrompt(continuation)
	if !ok || got != (goalPrompt{objective: "Ship it", turns: 1, maxTurns: 20, tokens: 1500, tokenLimit: 200000}) {
		t.Fatalf("parsed %+v, %v", got, ok)
	}

	broken := "Goal: x\nStatus: y\nTurns: a/b\nTokens: 1/2\n\n" + goalPromptLead + "."

	for _, own := range []string{"Goal: ship it", "hello", broken} {
		if _, ok := parseGoalPrompt(own); ok {
			t.Errorf("%q is the user's own message", own)
		}
	}
}

func TestGoalPromptDrawsAsACard(t *testing.T) {
	c := &Chat{}
	text := ansi.Strip(strings.Join(c.userLines(continuation, 80), "\n"))

	for _, want := range []string{"│ goal  Ship it", "1/20 turns", "1.5k/200k tokens"} {
		if !strings.Contains(text, want) {
			t.Errorf("card lacks %q:\n%s", want, text)
		}
	}

	if strings.Contains(text, goalPromptLead) {
		t.Errorf("the instructions show:\n%s", text)
	}
}

func TestInterruptedCall(t *testing.T) {
	c := &Chat{}
	card := fe.ToolCard{Name: toolBash, Status: fe.ToolRunning}

	if c.interrupted(card) {
		t.Fatal("a working agent's call runs")
	}

	c.SetIdle(true)

	if got := c.mixCardStatus(card); got != statusInterrupted || c.mixState(card) != stateWarned {
		t.Fatalf("status = %q, state = %v", got, c.mixState(card))
	}
}
