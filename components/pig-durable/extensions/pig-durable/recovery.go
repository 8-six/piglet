package pigdurable

import (
	"errors"
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/agents"
	"github.com/8-six/truffle/extensions/pig-durable/internal/background"
	"github.com/8-six/truffle/extensions/pig-durable/internal/goal"
	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
)

// The answers of the question a session with interrupted work opens with.
const (
	choiceResume = "Resume"
	choiceAlways = "Always resume automatically"
	choiceNo     = "Not now"
)

const (
	messageType = "pig-durable"
	// maxAutomatic is how many times in a row work is resumed without asking before a run settles, so that work which
	// takes the process down does not come back forever.
	maxAutomatic = 5
	// reloadSettle is how long a question waits after /reload. PiG runs session_start while its "Reloading" box holds
	// the editor and then puts the editor back, over a dialog opened meanwhile. No event says the reload ended.
	reloadSettle = 2 * time.Second
)

// recovery offers, when a session opens, the work a restart cut off.
type recovery struct {
	gate   *journal.Gate
	agents *agents.Module
	jobs   *background.Module
	goal   *goal.Module

	mu       sync.Mutex // guards attempts and release
	attempts int
	release  func() // drops the session's lock
}

// registerRecovery adds the handlers that record the main agent's turns and offer interrupted work.
func registerRecovery(e *sdk.Extension, r *recovery) {
	announce := announcer()

	e.MessageRenderer(messageType, messageRenderer)
	e.OnEvent(sdk.EventSessionStart, func(ctx sdk.Context, data map[string]any) (any, error) {
		if r.agents.IsChild(ctx) {
			return nil, nil //nolint:nilnil // PiG's handler signature
		}

		announce(ctx)
		r.start(ctx, data)

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
	e.OnEvent(sdk.EventAgentStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		r.turn(ctx, journal.StatusRunning)

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
	e.OnEvent(sdk.EventAgentSettled, func(ctx sdk.Context, _ map[string]any) (any, error) {
		r.turn(ctx, journal.StatusDone)

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
	e.OnSessionShutdown(func(ctx sdk.Context, _ map[string]any) (any, error) {
		if !r.agents.IsChild(ctx) {
			r.unlock()
		}

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
}

// turn records that the main agent's run started or settled. A settled run ends a series of automatic recoveries.
func (r *recovery) turn(ctx sdk.Context, status string) {
	if r.agents.IsChild(ctx) || r.gate.Closed() {
		return
	}

	// A turn that cannot be saved still runs; only a restart loses it.
	_ = ctx.AppendEntry(journal.EntryType, journal.Record{Kind: journal.KindTurn, Status: status})

	r.mu.Lock()
	reset := status == journal.StatusDone && r.attempts > 0

	if reset {
		r.attempts = 0
	}
	r.mu.Unlock()

	if reset {
		_ = ctx.AppendEntry(journal.EntryType, journal.Record{Kind: journal.KindRecovery}) // as above
	}
}

// start restores what the session recorded and offers what was cut off.
func (r *recovery) start(ctx sdk.Context, data map[string]any) {
	r.gate.Open()

	if !r.lock(ctx) {
		return
	}

	branch, err := ctx.SessionManager().GetBranch(nil)
	if err != nil {
		return // no session log: nothing was recorded
	}

	state := journal.Replay(branch)

	reason, _ := data["reason"].(string)
	if reason == "fork" {
		for _, record := range disowned(state) {
			_ = ctx.AppendEntry(journal.EntryType, record) // unsaved, the fork only asks about it once more
		}

		return
	}

	r.mu.Lock()
	r.attempts = state.Attempts
	r.mu.Unlock()

	report(ctx, errors.Join(r.agents.Restore(ctx, state), r.jobs.Restore(ctx, state)))

	goalText, active := r.goal.Active()
	if !active {
		goalText = ""
	}

	work := interrupted(state, goalText)
	if work.empty() || !ctx.HasUI() {
		return
	}

	var auto bool

	dir, err := sdk.AgentDir()
	if err == nil {
		auto = autoResume(settingsPath(dir)) && state.Attempts < maxAutomatic
	}

	// The question stays open as long as the user likes, which a session_start handler must not.
	if auto {
		go r.resumeAutomatically(ctx, work)

		return
	}

	var wait time.Duration
	if reason == "reload" {
		wait = reloadSettle
	}

	go r.ask(ctx, work, wait)
}

// report shows err as a warning; nil shows nothing.
func report(ctx sdk.Context, err error) {
	if err != nil {
		ctx.Notify("pig-durable: "+err.Error(), "warning")
	}
}
