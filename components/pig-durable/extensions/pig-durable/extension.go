// Package pigdurable provides agent modes, subagents, background bash jobs and session goals, and offers to resume
// what a restart cut off.
package pigdurable

import (
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/agents"
	"github.com/8-six/truffle/extensions/pig-durable/internal/background"
	"github.com/8-six/truffle/extensions/pig-durable/internal/goal"
	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
)

// Extension is the factory PiG calls. PiG gives every session its own instance, child sessions included.
//
// Recovery is registered last: its session_start handler runs after the others have loaded their state.
func Extension() *sdk.Extension {
	e := sdk.New("pig-durable")
	gate := &journal.Gate{}

	modes := agents.Register(e, gate)
	jobs := background.Register(e, gate, modes.IsChild)
	goals := goal.Register(e)

	registerRecovery(e, &recovery{gate: gate, agents: modes, jobs: jobs, goal: goals})

	return e
}
