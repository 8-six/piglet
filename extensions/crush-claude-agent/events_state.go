package crushclaudeagent

import (
	"sync"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// stateAnnouncer publishes the bridge's [State] when a session starts, and again whenever the crush extension asks.
func stateAnnouncer(a *app) sdk.EventFunc {
	var once sync.Once

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		once.Do(func() {
			_, _ = ctx.Events().On(StateRequest, func(ctx sdk.Context, _ any) error {
				a.publishState(ctx)

				return nil
			})
		})

		a.publishState(ctx)

		return nil, nil
	}
}

// publishState emits the current [State]; a stale context drops it, as a status would be.
func (a *app) publishState(ctx sdk.Context) {
	defer func() { _ = recover() }()

	_ = ctx.Events().Emit(StateChannel, a.state())
}

// state is the plan, fast mode and account as they stand.
func (a *app) state() State {
	a.mu.Lock()
	account := a.account
	a.mu.Unlock()

	return State{Plan: a.bridge.Plan(), Fast: a.bridge.FastMode(), Account: account}
}

// setAccount records the session's account profile.
func (a *app) setAccount(name string) {
	a.mu.Lock()
	a.account = name
	a.mu.Unlock()
}
