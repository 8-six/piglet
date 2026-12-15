package subagent

import (
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// listener follows the child's events for the panel, the turn limit, and wake-ups after the run ended.
func (m *Manager) listener(run *Run) sdk.AgentSessionEventListener {
	return func(event map[string]any) {
		kind := value.As[string](event["type"])

		run.mu.Lock()
		result := m.updateEvent(run, event, kind)

		session := run.session
		run.mu.Unlock()

		if result.steer && session != nil {
			// The run may have ended already.
			_ = session.Steer("You have reached your turn limit. Stop now and reply with your report of what you did and found.")
		}

		if result.abort && session != nil {
			go func() { _ = session.Abort() }()
		}

		if result.settled {
			go m.finish(run, nil)
		}

		if result.changed || result.wokeUp {
			m.Registry.changed()
		}
	}
}

type eventResult struct {
	changed, steer, abort, wokeUp, settled bool
}

func (m *Manager) updateEvent(run *Run, event map[string]any, kind string) eventResult {
	result := eventResult{changed: true}

	switch kind {
	case "agent_start":
		// Something other than execute started a turn: a background task's notification woke the child.
		if !run.prompting && run.status.Finished() {
			run.status, run.woken, run.ended = Running, true, time.Time{}
			run.done = make(chan struct{})
			result.wokeUp = true
		}

	case "agent_end":
		result.settled = run.woken && !run.prompting && run.status == Running

	case "tool_execution_start":
		run.currentTool = value.As[string](event["toolName"])

	case "tool_execution_end":
		run.currentTool = ""

	case "message_end":
		run.tokens, run.output = usageOf(event, run.tokens, run.output)

	case "turn_end":
		result.steer, result.abort = m.turnEnd(run)

	default:
		result.changed = false
	}

	return result
}

func (m *Manager) turnEnd(run *Run) (steer, abort bool) {
	run.turns++
	if run.maxTurns <= 0 {
		return false, false
	}

	grace := max(m.Settings().Subagents.GraceTurns, 0)

	if run.turns >= run.maxTurns && !run.wrapUpSent {
		run.wrapUpSent, steer = true, true
	}

	if run.turns >= run.maxTurns+grace {
		run.stopRequest, abort = true, true
	}

	return steer, abort
}

// usageOf reads an assistant message_end event: the context size after the reply, and output plus what the reply wrote.
// Anything else leaves tokens and output as they were.
func usageOf(event map[string]any, tokens, output int) (contextTokens, outputTokens int) {
	message, ok := event["message"].(map[string]any)
	if !ok || value.As[string](message["role"]) != "assistant" {
		return tokens, output
	}

	usage, ok := message["usage"].(map[string]any)
	if !ok || usage == nil {
		return tokens, output
	}

	total := count(usage["totalTokens"])
	if total == 0 {
		total = count(usage["input"]) + count(usage["output"]) + count(usage["cacheRead"]) + count(usage["cacheWrite"])
	}

	return total, output + count(usage["output"])
}

// count is a JSON or Go number as an int; anything else is 0.
func count(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	default:
		return 0
	}
}
