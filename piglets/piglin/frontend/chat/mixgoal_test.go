package chat

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

const continuation = "Goal: Ship it\nStatus: active\nTurns: 1/20\nTokens: 1500/200000\n\n" +
	goalPromptLead + " When it is, call the goal tool."

func TestChat_ParsesGoalPrompt(t *testing.T) {
	got, ok := parseGoalPrompt(continuation)
	if !ok || got != (goalPrompt{objective: "Ship it", turns: 1, maxTurns: 20, tokens: 1500, tokenLimit: 200000}) {
		t.Fatalf("parsed %+v, %v", got, ok)
	}

	broken := "Goal: x\nStatus: y\nTurns: a/b\nTokens: 1/2\n\n" + goalPromptLead + "."

	for _, own := range []string{"Goal: ship it", plainWord, broken} {
		if _, ok := parseGoalPrompt(own); ok {
			t.Errorf("%q is the user's own message", own)
		}
	}
}

func TestChat_GoalPromptDrawsAsACard(t *testing.T) {
	c := &Chat{}
	text := ansi.Strip(strings.Join(c.userLines(continuation, 80), "\n"))

	for _, want := range []string{"◆ goal  Ship it", "1/20 turns", "1.5k/200k tokens"} {
		if !strings.Contains(text, want) {
			t.Errorf("card lacks %q:\n%s", want, text)
		}
	}

	if strings.Contains(text, goalPromptLead) {
		t.Errorf("the instructions show:\n%s", text)
	}
}

func TestChat_InterruptedCall(t *testing.T) {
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

func TestChat_FinishedJobStopsReadingAsRunning(t *testing.T) {
	c := &Chat{}
	card := fe.ToolCard{
		Name: toolBash, Status: fe.ToolDone, Output: "Started background job abc123. Log: /tmp/x.log",
		Arguments: map[string]any{"command": "sleep 4", "background": true},
	}
	c.Apply(fe.Op{Kind: fe.Insert, ID: "1", Node: card})
	c.SetWork(map[string]string{"abc123": statusRunning})

	if got := c.backgroundStatus(card); got != statusRunning {
		t.Fatalf("status = %q", got)
	}

	c.entries[0].lines = []string{"stale"}
	c.SetWork(nil)

	if c.entries[0].lines != nil {
		t.Fatal("the card of an ended job must be drawn again")
	}
}

func TestChat_StoppedSubagentDoesNotReadAsRunning(t *testing.T) {
	c := &Chat{}
	card := fe.ToolCard{Name: toolAgent, Status: fe.ToolDone, Output: "Started subagent a-1 (explore)."}

	c.SetWork(map[string]string{"a-1": "stopped"})

	if c.mixState(card) != stateWarned || c.mixCardStatus(card) != "stopped" {
		t.Fatalf("state = %v, status = %q", c.mixState(card), c.mixCardStatus(card))
	}
}

func TestChat_RecallCardNamesWhatItLookedUp(t *testing.T) {
	for want, args := range map[string]map[string]any{
		`"port 4173"`: {"query": "port 4173"},
		"entry a1b2":  {"id": "a1b2"},
	} {
		if got, _ := mixTarget(fe.ToolCard{Name: toolRecall, Arguments: args, Status: fe.ToolDone}); got != want {
			t.Errorf("target = %q, want %q", got, want)
		}
	}
}
