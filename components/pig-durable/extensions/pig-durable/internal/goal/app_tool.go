package goal

// toolAction handles the goal tool's actions.
func (a *app) toolAction(h host, action, reason string) (string, error) {
	switch action {
	case actionStatus:
		return summary(a.current()), nil
	case actionComplete:
		return a.complete(h, reason)
	case actionBlocked:
		return a.block(h, reason)
	default:
		return "", errAction
	}
}

// complete marks the goal completed from the model tool.
func (a *app) complete(h host, reason string) (string, error) {
	old := a.current()
	if old.Text == "" || old.Status == statusCleared {
		return "", errNoGoal
	}

	nowSec := h.now().Unix()

	a.mu.Lock()
	state := old
	state.Status, state.StopReason, state.Reason, state.UpdatedAt = statusDone, stopCompleted, reason, nowSec
	a.state, a.pending, a.failure = state, false, ""
	a.mu.Unlock()

	a.save(h, state)

	return "Goal marked completed.", nil
}

// block pauses the goal as blocked by the model.
func (a *app) block(h host, reason string) (string, error) {
	old := a.current()
	if old.Text == "" || old.Status == statusCleared {
		return "", errNoGoal
	}

	if reason == "" {
		reason = "blocked"
	}

	nowSec := h.now().Unix()

	a.mu.Lock()
	state := old
	state.Status, state.StopReason, state.Reason, state.UpdatedAt = statusPaused, stopBlocked, reason, nowSec
	a.state, a.pending, a.failure = state, false, ""
	a.mu.Unlock()

	a.save(h, state)

	return "Goal paused as blocked: " + reason, nil
}
