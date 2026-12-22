package subagent

import (
	"time"

	"github.com/8-six/truffle/extensions/pig-kit/value"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// usageKind is the kind of the parent session's usage entries for a subagent's model calls.
const usageKind = "subagent"

// usageRecord is the parent session's usage entry for a child's assistant message_end event, so the session's token and
// cost totals include its subagents; false for any other event and for a reply that used nothing.
func usageRecord(event map[string]any, runID string) (sdk.UsageRecord, bool) {
	message, ok := event["message"].(map[string]any)
	if !ok || value.As[string](message["role"]) != "assistant" {
		return sdk.UsageRecord{}, false
	}

	usage, ok := message["usage"].(map[string]any)
	if !ok || !usedAnything(usage) {
		return sdk.UsageRecord{}, false
	}

	return sdk.UsageRecord{
		Kind: usageKind, Provider: value.As[string](message["provider"]), Model: value.As[string](message["model"]),
		Usage: usage, Note: runID,
	}, true
}

// usedAnything reports whether a usage object counts any token or cost.
func usedAnything(usage map[string]any) bool {
	for _, key := range []string{"input", "output", "cacheRead", "cacheWrite", "totalTokens"} {
		if count(usage[key]) > 0 {
			return true
		}
	}

	cost, _ := usage["cost"].(map[string]any)

	total, _ := cost["total"].(float64)

	return total > 0
}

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

		if result.usage != nil {
			go m.recordUsage(*result.usage)
		}
	}
}

type eventResult struct {
	changed, steer, abort, wokeUp, settled bool

	// usage is the parent session's usage entry for a reply of the child; nil for none.
	usage *sdk.UsageRecord
}

// recordUsage appends record to the parent session. A parent that is gone or refuses it loses the figure, which only
// the totals show.
func (m *Manager) recordUsage(record sdk.UsageRecord) {
	ctx, ok := m.Latest()
	if !ok {
		return
	}

	_ = ctx.AppendUsage(record)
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
		result.usage = messageEnd(run, event)

	case "turn_end":
		result.steer, result.abort = m.turnEnd(run)

	default:
		result.changed = false
	}

	return result
}

// usageOf reads an assistant message_end event: the context size after the reply, and output plus what the reply wrote.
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
