package goal

import "github.com/Pi-in-Go/PiG/extensions/sdk"

// Module is the registered goal, as recovery after a restart uses it.
type Module struct{ app *app }

// Active returns the objective of the goal that is being worked on.
func (m *Module) Active() (string, bool) {
	state := m.app.current()

	return state.Text, state.Status == statusActive
}

// Continue sends the active goal's next continuation, counted against its budget.
func (m *Module) Continue(ctx sdk.Context) { m.app.recover(ctxHost{ctx: ctx}) }

// Pause stops the goal until /goal resume.
func (m *Module) Pause(ctx sdk.Context) error { return m.app.pause(ctxHost{ctx: ctx}) }

// recover continues a goal a restart cut off, or marks it budget-exhausted.
func (a *app) recover(h host) {
	a.mu.Lock()
	state := a.state

	if state.Status != statusActive || a.pending {
		a.mu.Unlock()

		return
	}

	state, cont := a.nextTurn(h, state)
	a.state = state
	a.mu.Unlock()

	a.save(h, state)

	if cont {
		a.sendGoal(h, state)
	}
}
