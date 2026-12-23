package goal

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/8-six/piglin/extensions/pig-kit/subcommand"
)

// current is the goal state as of now.
func (a *app) current() State {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.state
}

// subcommands are what /goal completes.
func subcommands() []subcommand.Command {
	return []subcommand.Command{
		{Name: commandEdit, Description: "Change the text of the goal", Args: subcommand.Free},
		{Name: commandPause, Description: "Stop starting turns for the goal"},
		{Name: commandResume, Description: "Go on with the goal"},
		{Name: commandDone, Description: "Mark the goal as met"},
		{Name: commandClear, Description: "Drop the goal"},
	}
}

// parse reads the arguments of /goal into one command; maxText bounds the objective length.
func parse(args string, maxText int) (kind, text string, err error) {
	raw := strings.TrimSpace(args)

	switch raw {
	case "":
		return commandOpen, "", nil
	case commandPause, commandResume, commandClear, commandDone:
		return raw, "", nil
	case commandEdit:
		return "", "", fmt.Errorf("%w: /%s edit <text>", errUsage, CommandName)
	}

	if rest, ok := strings.CutPrefix(raw, commandEdit+" "); ok {
		text = strings.TrimSpace(rest)
		if text == "" {
			return "", "", fmt.Errorf("%w: /%s edit <text>", errUsage, CommandName)
		}

		err = validateText(text, maxText)
		if err != nil {
			return "", "", err
		}

		return commandEdit, text, nil
	}

	err = validateText(raw, maxText)
	if err != nil {
		return "", "", err
	}

	return commandSet, raw, nil
}

// validateText checks the objective against the character limit maxText.
func validateText(text string, maxText int) error {
	if strings.TrimSpace(text) == "" {
		return errEmptyText
	}

	if n := utf8.RuneCountInString(text); n > maxText {
		return fmt.Errorf("%w: %d characters; the limit is %d", errTooLong, n, maxText)
	}

	return nil
}

// apply carries out a parsed command other than opening the overlay.
func (a *app) apply(h host, kind, text string) error {
	switch kind {
	case commandSet:
		a.start(h, text)
	case commandEdit:
		return a.edit(h, text)
	case commandPause:
		return a.pause(h)
	case commandResume:
		return a.resume(h)
	case commandClear:
		a.clear(h)
	case commandDone:
		return a.done(h)
	default:
		return errUsage
	}

	return nil
}

// start sets a new goal, resets its counters and sends its first message.
func (a *app) start(h host, text string) {
	cfg := h.settings()
	nowSec := h.now().Unix()
	state := State{
		Text: text, Status: statusActive, MaxTurns: cfg.MaxTurns, MaxTokens: cfg.MaxTokens, CreatedAt: nowSec,
		UpdatedAt: nowSec,
	}

	a.activate(h, state)
}

// edit replaces the objective of an existing goal, keeping the counters while it is active.
func (a *app) edit(h host, text string) error {
	old := a.current()
	if old.Text == "" || old.Status == statusCleared {
		return errNoGoal
	}

	cfg := h.settings()
	created := old.CreatedAt
	nowSec := h.now().Unix()

	if created == 0 {
		created = nowSec
	}

	state := State{
		Text: text, Status: statusActive, MaxTurns: cfg.MaxTurns, MaxTokens: cfg.MaxTokens, CreatedAt: created,
		UpdatedAt: nowSec,
	}

	if old.Status == statusActive {
		state.Turns, state.Tokens = old.Turns, old.Tokens
	}

	a.activate(h, state)

	return nil
}

// activate stores a new or edited goal and sends its first message.
func (a *app) activate(h host, state State) {
	a.mu.Lock()
	a.state, a.pending, a.failure = state, false, ""
	a.mu.Unlock()

	a.save(h, state)
	a.sendGoal(h, state)
}

// pause stops continuation until resume.
func (a *app) pause(h host) error {
	a.mu.Lock()
	old := a.state

	if old.Text == "" || old.Status == statusCleared {
		a.mu.Unlock()

		return errNoGoal
	}

	if old.Status == statusDone {
		a.mu.Unlock()

		return errCompleted
	}

	state := old
	state.Status, state.StopReason, state.Reason, state.UpdatedAt = statusPaused, stopPaused, "", h.now().Unix()
	a.state, a.pending, a.failure = state, false, ""
	a.mu.Unlock()

	a.save(h, state)

	return nil
}

// resume restarts a paused, blocked, aborted or failed goal with its counters kept.
func (a *app) resume(h host) error {
	a.mu.Lock()
	old := a.state

	if old.Text == "" || old.Status == statusCleared {
		a.mu.Unlock()

		return errNoGoal
	}

	if old.Status == statusDone {
		a.mu.Unlock()

		return errCompleted
	}

	state := old
	state.Status, state.StopReason, state.Reason, state.UpdatedAt = statusActive, "", "", h.now().Unix()
	a.state, a.pending, a.failure = state, false, ""
	a.mu.Unlock()

	a.save(h, state)
	a.sendGoal(h, state)

	return nil
}

// clear wipes the goal and leaves a cleared tombstone so the clear survives resume.
func (a *app) clear(h host) {
	cfg := h.settings()
	nowSec := h.now().Unix()
	state := State{
		Status: statusCleared, MaxTurns: cfg.MaxTurns, MaxTokens: cfg.MaxTokens, UpdatedAt: nowSec, StopReason: stopCleared,
	}

	a.mu.Lock()
	a.state, a.pending, a.failure = state, false, ""
	a.mu.Unlock()

	a.save(h, state)
}

// done marks the goal completed at the user's request.
func (a *app) done(h host) error {
	a.mu.Lock()
	old := a.state

	if old.Text == "" || old.Status == statusCleared {
		a.mu.Unlock()

		return errNoGoal
	}

	if old.Status == statusDone {
		a.mu.Unlock()

		return errCompleted
	}

	nowSec := h.now().Unix()
	state := old
	state.Status, state.StopReason, state.Reason, state.UpdatedAt = statusDone, stopCompleted, "", nowSec
	a.state, a.pending, a.failure = state, false, ""
	a.mu.Unlock()

	a.save(h, state)

	return nil
}
