package chat

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestSetWork_UpdatesTheCardsOfRunningWork(t *testing.T) {
	agent := fe.ToolCard{Name: toolAgent, Status: fe.ToolDone, Output: "Started subagent a-1 (x)"}
	job := fe.ToolCard{
		Name: toolBash, Status: fe.ToolDone, Output: "Started background job j1. Log: /l",
		Arguments: map[string]any{"command": "make"},
	}
	c := Chat{entries: []entry{{node: agent, lines: []string{"x"}}, {node: job, lines: []string{"x"}}}}

	c.SetWork(map[string]string{"a-1": statusRunning, "j1": statusRunning})

	for i, card := range []fe.ToolCard{agent, job} {
		if c.mixCardStatus(card) != statusRunning || c.entries[i].lines != nil {
			t.Errorf("%s = %q", card.Name, c.mixCardStatus(card))
		}
	}

	c.SetWork(map[string]string{"j1": "exit 3"})

	if word, _ := c.stateWord(job, c.mixState(job)); word != "exit 3" || c.mixState(job) != stateFailed {
		t.Errorf("failed job: %q, state %v", word, c.mixState(job))
	}

	c.SetWork(nil)

	if c.backgroundStatus(agent) != "" || c.backgroundStatus(job) != "" || c.mixCardStatus(job) != "done" {
		t.Error("finished work still runs")
	}
}
