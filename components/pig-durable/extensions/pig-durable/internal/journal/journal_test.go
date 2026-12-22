package journal

import (
	"encoding/json"
	"testing"
)

// The keys and types of a session entry the tests build.
const (
	entryType    = "type"
	entryContent = "content"
	entryMessage = "message"
	entryRole    = "role"
)

// custom is a branch entry holding record, decoded the way the host hands entries over.
func custom(t *testing.T, record Record) map[string]any {
	t.Helper()

	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}

	var data map[string]any

	err = json.Unmarshal(raw, &data)
	if err != nil {
		t.Fatal(err)
	}

	return map[string]any{entryType: "custom", "customType": EntryType, "data": data}
}

func TestReplay_KeepsTheNewestRecord(t *testing.T) {
	agent := &Agent{Mode: "explore"}
	state := Replay([]map[string]any{
		custom(t, Record{Kind: KindAgent, ID: "a", Status: StatusRunning, Agent: agent}),
		custom(t, Record{Kind: KindAgent, ID: "b", Status: StatusRunning, Agent: agent}),
		custom(t, Record{Kind: KindAgent, ID: "a", Status: StatusDone, Agent: agent}),
		custom(t, Record{Kind: KindJob, ID: "j", Status: StatusRunning, Job: &Job{Command: "sleep 1"}}),
		custom(t, Record{Kind: KindAgent, ID: "broken", Status: StatusRunning}),
		custom(t, Record{Kind: KindTurn, Status: StatusRunning}),
		custom(t, Record{Kind: KindRecovery, Attempts: 2}),
		{entryType: "custom", "customType": "pig-goal", "data": map[string]any{"kind": KindTurn}},
	})

	a := state.Agents
	if len(a) != 2 || a[0].ID != "a" || a[0].Unfinished() || !a[1].Unfinished() {
		t.Fatalf("agents = %+v", state.Agents)
	}

	if len(state.Jobs) != 1 || state.Jobs[0].Job.Command != "sleep 1" {
		t.Fatalf("jobs = %+v", state.Jobs)
	}

	if !state.TurnRunning || state.Attempts != 2 {
		t.Fatalf("turn = %v, attempts = %d", state.TurnRunning, state.Attempts)
	}
}

func TestReplay_EndsTheTurnWhenItSettled(t *testing.T) {
	state := Replay([]map[string]any{
		custom(t, Record{Kind: KindTurn, Status: StatusRunning}),
		custom(t, Record{Kind: KindTurn, Status: StatusDone}),
	})

	if state.TurnRunning {
		t.Fatal("a settled turn reads as running")
	}
}

func TestDelivered_Records(t *testing.T) {
	state := Replay([]map[string]any{
		{entryType: "custom_message", entryContent: "Subagent a (explore) done after 1s"},
		{entryType: entryMessage, entryMessage: map[string]any{
			entryRole:    "toolResult",
			entryContent: []any{map[string]any{entryType: "text", "text": "Bash job j finished (exit 0)."}},
		}},
		{entryType: entryMessage, entryMessage: map[string]any{entryRole: "assistant", entryContent: "Subagent c ("}},
	})

	for prefix, want := range map[string]bool{
		"Subagent a (": true, "Bash job j finished": true, "Subagent b (": false, "Subagent c (": false,
	} {
		if got := state.Delivered(prefix); got != want {
			t.Errorf("Delivered(%q) = %v", prefix, got)
		}
	}
}

func TestGate_ClosesOnce(t *testing.T) {
	var gate Gate
	if gate.Closed() {
		t.Fatal("the zero gate is closed")
	}

	gate.Close()

	if !gate.Closed() {
		t.Fatal("Close left it open")
	}

	gate.Open()

	if gate.Closed() {
		t.Fatal("Open left it closed")
	}
}

func TestReplay_EndsATurnAtACompleteReply(t *testing.T) {
	running := custom(t, Record{Kind: KindTurn, Status: StatusRunning})
	reply := func(stop string) map[string]any {
		message := map[string]any{entryRole: "assistant", "stopReason": stop}

		return map[string]any{entryType: entryMessage, entryMessage: message}
	}

	for stop, cut := range map[string]bool{"stop": false, "toolUse": true, "aborted": true} {
		if got := Replay([]map[string]any{running, reply(stop)}).TurnRunning; got != cut {
			t.Errorf("after a %q reply: TurnRunning = %v", stop, got)
		}
	}
}
