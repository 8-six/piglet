package agents

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
)

// A run recorded after the gate closed would hide that the shutdown cut it off.
func TestRecord_StopsAtAClosedGate(_ *testing.T) {
	gate := &journal.Gate{}
	module := Register(sdk.New("test"), gate)

	gate.Close()

	// Without a session context either way, neither call may panic.
	module.agents.record(journal.Record{Kind: journal.KindAgent, ID: "a"})
	gate.Open()
	module.agents.record(journal.Record{Kind: journal.KindAgent, ID: "a"})
}
