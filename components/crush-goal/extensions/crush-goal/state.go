package crushgoal

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Names of what crush-goal puts into PiG.
const (
	// EntryType is the custom session entry that stores the goal state.
	EntryType = "crush-goal"
	// Channel carries the [State] report to the crush extension, which relays it into the live file.
	Channel = "pig-crush:goal"
	// Request asks the extension to publish a fresh report.
	Request = "pig-crush:goal:request"
	// CommandName is the slash command.
	CommandName = "goal"
	// ToolName is the goal tool the model calls to complete, block or inspect the goal.
	ToolName = "goal"
	// WidgetKey is the pill above the editor while a goal is active.
	WidgetKey = "crush-goal"
	// MaxText is the default character limit of a goal objective.
	MaxText = 4000
	// MaxTurns is the default continuation turn budget of a goal.
	MaxTurns = 20
	// MaxTokens is the default token budget of a goal.
	MaxTokens = 200000
)

// Statuses of a goal.
const (
	statusActive  = "active"
	statusPaused  = "paused"
	statusDone    = "completed"
	statusCleared = "cleared"
	statusBudget  = "budget-exhausted"
)

// Actions of the goal tool.
const (
	actionComplete = "complete"
	actionBlocked  = "blocked"
	actionStatus   = "status"
)

// Stop reasons of a goal.
const (
	stopCompleted = "completed"
	stopBlocked   = "blocked"
	stopBudget    = "budget"
	stopPaused    = "paused"
	stopCleared   = "cleared"
	stopAborted   = "aborted"
	stopError     = "error"
)

// Commands of /goal.
const (
	commandOpen   = "open"
	commandSet    = "set"
	commandEdit   = "edit"
	commandPause  = "pause"
	commandResume = "resume"
	commandClear  = "clear"
	commandDone   = "done"
)

// Errors shown to the user and the model.
var (
	errEmptyText = errors.New("goal text is empty")
	errTooLong   = errors.New("goal text is too long")
	errNoGoal    = errors.New("no goal set")
	errCompleted = errors.New("goal is already completed")
	errUsage     = errors.New("usage: /goal [<objective> | edit <objective> | pause | resume | clear | done]")
	errAction    = errors.New("unknown goal action; use complete, blocked or status")
)

// State is the goal and its usage. It is what the crush-goal custom session entry stores, what the extension publishes
// on [Channel] and what the live file's "goal" field carries.
type State struct {
	// Text is the objective, at most the configured maxText characters.
	Text string `json:"text"`
	// Status is active, paused, completed, cleared or budget-exhausted.
	Status string `json:"status"`
	// Turns counts the continuation turns injected so far.
	Turns int `json:"turns"`
	// MaxTurns is the turn budget.
	MaxTurns int `json:"maxTurns"`
	// Tokens counts the assistant usage since the goal started or was edited while active.
	Tokens int `json:"tokens"`
	// MaxTokens is the token budget.
	MaxTokens int `json:"maxTokens"`
	// CreatedAt and UpdatedAt are Unix seconds.
	CreatedAt  int64  `json:"createdAt"`
	UpdatedAt  int64  `json:"updatedAt"`
	StopReason string `json:"stopReason,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// host is what the goal state machine needs from PiG, so tests can drive turns with a fake host.
type host interface {
	now() time.Time
	branch() ([]map[string]any, error)
	appendEntry(state State) error
	sendUser(content, deliverAs string) error
	idle() bool
	publish(state State)
	widget(state State)
	notify(message string)
	settings() settings
}

// app is the session's goal state machine. A handler may run while another reads it, so every field goes through mu.
type app struct {
	mu      sync.Mutex // guards every field below
	state   State
	running bool   // an agent run is active
	pending bool   // a goal message was sent and the run it starts has not begun yet
	failure string // stop reason found at agent_end for the run that is settling
	once    sync.Once
}

// current is the goal state as of now.
func (a *app) current() State {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.state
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

// save persists and publishes a state change; a failed append still keeps the live report current.
func (a *app) save(h host, state State) {
	err := h.appendEntry(state)
	if err != nil {
		h.notify("goal: save: " + err.Error())
	}

	h.publish(state)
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

// restore rebuilds the state from the latest crush-goal entry on the session branch and publishes it.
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

// compact keeps the goal on the branch after a compaction, appending the in-memory state again when compaction
// dropped it from the branch.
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

// show publishes the report and updates the pill.
func (a *app) show(h host) {
	state := a.current()
	h.publish(state)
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

// settled continues an active goal when the run that just ended leaves budget, or records why it stops.
func (a *app) settled(h host, data map[string]any) {
	aborted, _ := data["aborted"].(bool)

	a.mu.Lock()
	a.running = false
	failure := a.failure

	if aborted {
		failure = stopAborted
	}

	a.failure = ""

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

// stateFromEntries is the latest crush-goal custom entry on a branch; malformed entries are skipped.
func stateFromEntries(entries []map[string]any) (State, bool) {
	for _, entry := range slices.Backward(entries) {
		if entry["type"] != "custom" || entry["customType"] != EntryType {
			continue
		}

		raw, err := json.Marshal(entry["data"])
		if err != nil {
			continue
		}

		var state State
		if json.Unmarshal(raw, &state) != nil {
			continue
		}

		return state, true
	}

	return State{}, false
}

// goalPrompt is the message that starts a goal and every continuation: objective, status, usage and the contract.
func goalPrompt(state State) string {
	return fmt.Sprintf(
		"Goal: %s\nStatus: %s\nTurns: %d/%d\nTokens: %d/%d\n\n"+
			"Continue working toward the goal until it is fully achieved. When it is fully achieved, call the %s tool "+
			"with action \"complete\". If you are blocked, call the %s tool with action \"blocked\" and a short reason. "+
			"Never change or request new permissions to reach the goal.",
		state.Text, state.Status, state.Turns, state.MaxTurns, state.Tokens, state.MaxTokens, ToolName, ToolName,
	)
}

// summary is the human and model readable state of a goal.
func summary(state State) string {
	if state.Status == "" {
		return "No goal set."
	}

	if state.Status == statusCleared {
		return "Goal cleared."
	}

	out := fmt.Sprintf("Goal: %s\nStatus: %s\nTurns: %d/%d\nTokens: %d/%d",
		state.Text, state.Status, state.Turns, state.MaxTurns, state.Tokens, state.MaxTokens)

	if state.StopReason != "" {
		out += "\nStop reason: " + state.StopReason
	}

	if state.Reason != "" {
		out += " (" + state.Reason + ")"
	}

	return out
}

// lastStopReason is the stop reason of the last assistant message in an agent_end payload when it failed or aborted.
func lastStopReason(data map[string]any) string {
	messages, _ := data["messages"].([]any)

	for _, raw := range slices.Backward(messages) {
		msg, ok := raw.(map[string]any)
		if !ok || msg["role"] != "assistant" {
			continue
		}

		reason, _ := msg["stopReason"].(string)
		if reason == stopError || reason == stopAborted {
			return reason
		}

		return ""
	}

	return ""
}

// usageTokens is the assistant message usage of a message_end payload: totalTokens when present, else input + output.
func usageTokens(data map[string]any) int {
	msg, _ := data["message"].(map[string]any)
	if msg["role"] != "assistant" {
		return 0
	}

	usage, _ := msg["usage"].(map[string]any)
	if usage == nil {
		return 0
	}

	if total := intValue(usage["totalTokens"]); total > 0 {
		return total
	}

	return intValue(usage["input"]) + intValue(usage["output"])
}

// intValue reads a JSON number as an int.
func intValue(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, _ := n.Int64()

		return int(i)
	default:
		return 0
	}
}
