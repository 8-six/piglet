package subagent

import "testing"

func TestUsageRecord_OnlyForAssistantSpend(t *testing.T) {
	spent := reply("assistant", map[string]any{"cost": map[string]any{"total": 0.1}})

	record, ok := usageRecord(spent, "run")
	if !ok || record.Note != "run" || record.Kind != usageKind {
		t.Errorf("record = %+v, %v", record, ok)
	}

	for _, event := range []map[string]any{
		{}, reply("user", map[string]any{"input": 1}), reply("assistant", map[string]any{"input": 0}),
	} {
		if _, ok = usageRecord(event, "run"); ok {
			t.Errorf("%v was recorded", event)
		}
	}
}

func TestUsageOf_AccumulatesOutput(t *testing.T) {
	total, output := usageOf(reply("assistant", map[string]any{"input": 3, "output": int64(2)}), 0, 5)
	if total != 5 || output != 7 {
		t.Errorf("usage = %d, %d", total, output)
	}

	if total, output = usageOf(map[string]any{}, 4, 5); total != 4 || output != 5 {
		t.Errorf("no message = %d, %d", total, output)
	}
}

func TestManager_ListenerTracksAWokenRun(t *testing.T) {
	m := testManager(t)
	run := newRun("a", Done)

	wake := m.updateEvent(run, nil, "agent_start")
	if !wake.wokeUp || run.status != Running || !run.woken {
		t.Fatalf("wake = %+v", wake)
	}

	m.listener(run)(map[string]any{"type": "tool_execution_start", "toolName": "read"})

	if run.currentTool != "read" {
		t.Errorf("tool = %q", run.currentTool)
	}

	m.listener(run)(map[string]any{"type": "tool_execution_end"})

	if !m.updateEvent(run, nil, "agent_end").settled || m.updateEvent(run, nil, "other").changed {
		t.Error("events are misread")
	}
}

func TestManager_TurnLimitSteersThenAborts(t *testing.T) {
	m := testManager(t)
	run := newRun("a", Running)

	if steer, abort := m.turnEnd(run); steer || abort {
		t.Error("an unlimited run was cut")
	}

	run.turns, run.maxTurns = 0, 1
	grace := m.Settings().Subagents.GraceTurns

	if steer, abort := m.turnEnd(run); !steer || abort {
		t.Errorf("at the limit: %v %v", steer, abort)
	}

	for range grace - 1 {
		m.turnEnd(run)
	}

	if steer, abort := m.turnEnd(run); steer || !abort || !run.stopRequest {
		t.Errorf("past the grace: %v %v", steer, abort)
	}
}
