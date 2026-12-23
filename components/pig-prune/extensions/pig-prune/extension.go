// Package pigprune prunes stale tool output when that keeps the prompt cache, caps long contexts, and adds compress,
// recall and /prune.
package pigprune

import (
	"fmt"
	"os"

	"github.com/8-six/piglin/extensions/pig-kit/subcommand"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-prune/internal/engine"
)

// noResult is what an event handler returns when it changes nothing.
func noResult() (any, error) {
	return nil, nil //nolint:nilnil // PiG's handler signature
}

// debugf writes to stderr when PIG_PRUNE_DEBUG is set.
func debugf(format string, args ...any) {
	if os.Getenv("PIG_PRUNE_DEBUG") != "" {
		// Nowhere to report a failed log write.
		_, _ = fmt.Fprintf(os.Stderr, "pig-prune: "+format+"\n", args...)
	}
}

// callsOf is the published shape of the pruned calls.
func callsOf(pruned []engine.Pruned) []Call {
	calls := make([]Call, 0, len(pruned))
	for _, p := range pruned {
		calls = append(calls, Call{ID: p.ID, Tool: p.Tool, Target: p.Target, Kind: p.Kind, Turn: p.Turn, Tokens: p.Tokens})
	}

	return calls
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	return newExtension(wallClock{})
}

// newExtension builds the extension with the given timer clock; tests inject a fake clock to avoid sleeping.
func newExtension(clock timerScheduler) *sdk.Extension {
	state := engine.NewState()
	state.SetClock(clock.Now)

	cwd, _ := os.Getwd()
	dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
	state.UseSettings(dir, cwd)

	timer := newPreExpiryTimer(clock)

	e := sdk.New("pig-prune")
	seen := &usageCursor{}

	e.OnEvent(sdk.EventSessionStart, sessionStart(state, timer))
	e.OnEvent(sdk.EventSessionTree, sessionTree(state, timer))
	e.OnEvent(sdk.EventContext, contextEvent(state, timer, seen))
	e.OnEvent(sdk.EventMessageEnd, messageEnd(state, timer))
	e.OnEvent(sdk.EventAgentSettled, agentSettled(state, timer, seen))
	e.OnEvent(sdk.EventSessionCompact, sessionCompact(state, timer))
	e.OnEvent(sdk.EventModelSelect, modelSelect(state, timer))
	e.OnEvent(sdk.EventSessionShutdown, sessionShutdown(state, timer))

	for _, event := range []string{
		sdk.EventUIPromptStart, sdk.EventInput, sdk.EventAgentStart, sdk.EventTurnStart, sdk.EventMessageStart,
		sdk.EventToolExecutionStart, sdk.EventToolExecutionEnd, sdk.EventUserBash,
	} {
		e.OnEvent(event, activity(state, timer))
	}

	e.RegisterCommand("prune", sdk.CommandOptions{
		Description: pruneDescription, Handler: pruneCommand(state, timer),
		GetArgumentCompletions: subcommand.Completions(subcommands(state)),
	})
	e.RegisterTool(compressTool(state))
	e.RegisterTool(recallTool(state))
	e.ToolRenderer(cardResolver)

	return e
}
