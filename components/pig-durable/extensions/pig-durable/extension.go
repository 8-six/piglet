// Package pigdurable adds agent modes, subagents, background jobs, goals and resume after a restart.
package pigdurable

import (
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/agents"
	"github.com/8-six/piglin/extensions/pig-durable/internal/background"
	"github.com/8-six/piglin/extensions/pig-durable/internal/goal"
	"github.com/8-six/piglin/extensions/pig-durable/internal/journal"
)

// Extension is the factory PiG calls, one instance per session.
//
// Recovery is registered last, after the others loaded their state.
func Extension() *sdk.Extension {
	e := sdk.New("pig-durable")
	gate := &journal.Gate{}

	modes := agents.Register(e, gate)
	jobs := background.Register(e, gate, modes.IsChild)
	goals := goal.Register(e)

	registerRecovery(e, &recovery{gate: gate, agents: modes, jobs: jobs, goal: goals})

	return e
}
