package goal

// save persists a state change and shows it on the pill; a failed append still keeps the pill current.
func (a *app) save(h host, state State) {
	err := h.appendEntry(state)
	if err != nil {
		h.notify("goal: save: " + err.Error())
	}

	h.widget(state)
}

// sendGoal sends the first message of a started or resumed goal, queueing it when an agent run is active.
func (a *app) sendGoal(h host, state State) {
	deliverAs := ""
	if !h.idle() {
		deliverAs = "followUp"
	}

	a.mu.Lock()
	a.pending = true
	a.mu.Unlock()

	err := h.sendUser(goalPrompt(state), deliverAs)
	if err != nil {
		a.mu.Lock()
		a.pending = false
		a.mu.Unlock()

		h.notify("goal: " + err.Error())
	}
}

// restore rebuilds the state from the latest pig-goal entry on the session branch and shows it.
func (a *app) restore(h host) {
	entries, err := h.branch()

	var state State

	found := false
	if err == nil {
		state, found = stateFromEntries(entries)
	}

	a.mu.Lock()
	a.running, a.pending, a.failure = false, false, ""

	if found {
		a.state = state
	} else {
		a.state = State{}
	}
	a.mu.Unlock()

	a.show(h)
}

// compact re-appends the goal when compaction dropped it from the branch.
func (a *app) compact(h host) {
	entries, err := h.branch()

	var disk State

	ok := false
	if err == nil {
		disk, ok = stateFromEntries(entries)
	}

	a.mu.Lock()
	cur := a.state
	useDisk := ok && disk.UpdatedAt >= cur.UpdatedAt

	if useDisk {
		a.state = disk
	}
	a.mu.Unlock()

	if !useDisk && cur.Status != "" && cur.Status != statusCleared {
		a.save(h, cur)

		return
	}

	a.show(h)
}

// show updates the pill.
func (a *app) show(h host) {
	state := a.current()
	h.widget(state)
}

// messageEnd accounts the assistant usage of a finished message while the goal is active.
func (a *app) messageEnd(h host, data map[string]any) {
	tokens := usageTokens(data)
	if tokens <= 0 {
		return
	}

	a.mu.Lock()
	if a.state.Status != statusActive {
		a.mu.Unlock()

		return
	}

	state := a.state
	state.Tokens += tokens
	state.UpdatedAt = h.now().Unix()
	a.state = state
	a.mu.Unlock()

	a.save(h, state)
}

// agentStart records that a run began, clearing the pending continuation marker.
func (a *app) agentStart() {
	a.mu.Lock()
	a.running, a.pending, a.failure = true, false, ""
	a.mu.Unlock()
}

// agentEnd keeps the stop reason of a run that ended in an error or an abort.
func (a *app) agentEnd(data map[string]any) {
	if willRetry, _ := data["willRetry"].(bool); willRetry {
		return
	}

	failure := lastStopReason(data)

	a.mu.Lock()
	if failure != "" {
		a.failure = failure
	}
	a.mu.Unlock()
}

// settled continues an active goal when the run that just ended leaves budget, or records why it stops. A goal
// whose run was cut by a quit stays active, for the next start to offer.
func (a *app) settled(h host, data map[string]any) {
	if quit, _ := data["quit"].(bool); quit {
		return
	}

	a.mu.Lock()
	a.running = false
	failure := a.takeFailure(data)

	if failure == stopAborted || failure == stopError {
		state, ok := a.pausedFor(h, failure)
		if !ok {
			a.mu.Unlock()

			return
		}

		a.state, a.pending = state, false
		a.mu.Unlock()

		a.save(h, state)

		return
	}

	state := a.state
	if state.Status != statusActive || a.pending || !h.idle() {
		a.mu.Unlock()

		return
	}

	state, cont := a.nextTurn(h, state)
	a.state = state

	if cont {
		a.pending = true
	}
	a.mu.Unlock()

	a.save(h, state)

	if !cont {
		return
	}

	err := h.sendUser(goalPrompt(state), "followUp")
	if err != nil {
		a.mu.Lock()
		a.pending = false
		a.mu.Unlock()

		h.notify("goal: " + err.Error())
	}
}

// takeFailure is why the settled run failed, empty when it did not, and forgets it; the caller holds mu.
func (a *app) takeFailure(data map[string]any) string {
	failure := a.failure
	a.failure = ""

	if aborted, _ := data["aborted"].(bool); aborted {
		return stopAborted
	}

	return failure
}

// pausedFor pauses the active goal with the run's failure stop reason; the caller holds mu.
func (a *app) pausedFor(h host, reason string) (State, bool) {
	old := a.state
	if old.Status != statusActive {
		return State{}, false
	}

	state := old
	state.Status, state.StopReason, state.UpdatedAt = statusPaused, reason, h.now().Unix()

	return state, true
}

// nextTurn increments the turn budget for a continuation or marks the goal budget-exhausted.
func (a *app) nextTurn(h host, state State) (State, bool) {
	if state.Turns >= state.MaxTurns || state.Tokens >= state.MaxTokens {
		state.Status, state.StopReason, state.UpdatedAt = statusBudget, stopBudget, h.now().Unix()

		return state, false
	}

	state.Turns++
	state.UpdatedAt = h.now().Unix()

	return state, true
}
