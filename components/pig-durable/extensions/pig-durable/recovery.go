package pigdurable

import (
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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

// cutOff is the work a restart interrupted.
type cutOff struct {
	agents, jobs []journal.Record
	goal         string // the active goal's objective
	turn         bool
}

// empty reports whether nothing was interrupted.
func (c cutOff) empty() bool {
	return len(c.agents) == 0 && len(c.jobs) == 0 && c.goal == "" && !c.turn
}

// summary names what was interrupted, such as "2 subagents, 1 bash job, the goal".
func (c cutOff) summary() string {
	var parts []string

	count := func(n int, noun string) {
		if n == 0 {
			return
		}

		if n > 1 {
			noun += "s"
		}

		parts = append(parts, strconv.Itoa(n)+" "+noun)
	}

	count(len(c.agents), "subagent")
	count(len(c.jobs), "bash job")

	if c.goal != "" {
		parts = append(parts, "the goal")
	}

	if c.turn {
		parts = append(parts, "the last turn")
	}

	return strings.Join(parts, ", ")
}

// notice is what the model is told on resume: the subagents continuing, the jobs that were lost and the cut turn.
func (c cutOff) notice(lost []string) string {
	lines := []string{"A restart interrupted this session."}

	for _, r := range c.agents {
		lines = append(lines, "Subagent "+r.ID+" is being resumed in the background and reports when it ends.")
	}

	if len(lost) > 0 {
		lines = append(lines, "These jobs were not run again. Check what they did before you repeat them:")
		lines = append(lines, lost...)
	}

	if c.turn {
		lines = append(lines, "Your last turn was cut off. A tool call without a result may have partly run: "+
			"check before repeating it, then carry on.")
	}

	return strings.Join(lines, "\n")
}

// details is what the card of the resume notice shows.
func (c cutOff) details() map[string]any {
	agentRows := make([]any, 0, len(c.agents))
	for _, r := range c.agents {
		agentRows = append(agentRows, map[string]any{detailID: r.ID, detailMode: r.Agent.Mode})
	}

	jobRows := make([]any, 0, len(c.jobs))
	for _, r := range c.jobs {
		jobRows = append(jobRows, map[string]any{detailID: r.ID, detailCommand: r.Job.Command, detailLog: r.Job.Log})
	}

	return map[string]any{detailResumed: c.summary(), detailAgents: agentRows, detailJobs: jobRows, detailTurn: c.turn}
}

// interrupted is what state and the goal show as unfinished.
func interrupted(state journal.State, goalText string) cutOff {
	c := cutOff{goal: goalText, turn: state.TurnRunning}

	for _, r := range state.Agents {
		if r.Unfinished() {
			c.agents = append(c.agents, r)
		}
	}

	for _, r := range state.Jobs {
		if r.Unfinished() {
			c.jobs = append(c.jobs, r)
		}
	}

	return c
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

// disowned closes the unfinished work a fork copied from its parent's records: the work is the parent's, so opening
// the fork again must not offer it.
func disowned(state journal.State) []journal.Record {
	var out []journal.Record

	for _, r := range slices.Concat(state.Agents, state.Jobs) {
		if r.Unfinished() {
			r.Status = journal.StatusStopped
			out = append(out, r)
		}
	}

	if state.TurnRunning {
		out = append(out, journal.Record{Kind: journal.KindTurn, Status: journal.StatusDone})
	}

	return out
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

// lock takes the session's lock; a session without a file has nothing another process could resume.
func (r *recovery) lock(ctx sdk.Context) bool {
	file, err := ctx.GetSessionFile()
	if err != nil || file == nil || *file == "" {
		return false
	}

	dir, err := sdk.AgentDir()
	if err != nil || dir == "" {
		return false
	}

	r.unlock()

	release, held, err := lockSession(filepath.Join(dir, "pig-durable", "locks"), *file)
	if err != nil {
		report(ctx, err)

		return false
	}

	if !held {
		ctx.Notify("Another PiG has this session open: its interrupted work was left alone.", "warning")

		return false
	}

	r.mu.Lock()
	r.release = release
	r.mu.Unlock()

	return true
}

func (r *recovery) unlock() {
	r.mu.Lock()
	release := r.release
	r.release = nil
	r.mu.Unlock()

	if release != nil {
		release()
	}
}

// resumeAutomatically resumes without asking and counts the attempt.
func (r *recovery) resumeAutomatically(ctx sdk.Context, work cutOff) {
	defer func() { _ = recover() }() // the session was replaced or reloaded meanwhile

	r.mu.Lock()
	r.attempts++
	attempts := r.attempts
	r.mu.Unlock()

	ctx.Notify("Resuming "+work.summary()+".", "info")
	report(ctx, ctx.AppendEntry(journal.EntryType, journal.Record{Kind: journal.KindRecovery, Attempts: attempts}))
	r.resume(ctx, work)
}

// ask asks what to do with the interrupted work, after wait.
func (r *recovery) ask(ctx sdk.Context, work cutOff, wait time.Duration) {
	defer func() { _ = recover() }() // the session was replaced or reloaded while the question was open

	time.Sleep(wait)

	answer, ok, err := ctx.Select("Resume "+work.summary()+"?", []string{choiceResume, choiceAlways, choiceNo})
	if err != nil {
		report(ctx, err)

		return // the work stays recorded and is offered next time
	}

	choice, _ := answer.(string)

	switch {
	case ok && choice == choiceAlways:
		dir, err := sdk.AgentDir()
		if err == nil {
			err = saveAutoResume(settingsPath(dir))
		}

		report(ctx, err)
		r.resume(ctx, work)
	case ok && choice == choiceResume:
		r.resume(ctx, work)
	default:
		r.dismiss(ctx, work)
	}
}

// resume continues the subagents, tells the model what was lost and continues the goal. An active goal starts the next
// turn itself; otherwise the notice does, for a cut turn or lost jobs.
func (r *recovery) resume(ctx sdk.Context, work cutOff) {
	lost, err := r.jobs.Lose(ctx, work.jobs)
	report(ctx, err)

	if work.turn {
		report(ctx, ctx.AppendEntry(journal.EntryType, journal.Record{Kind: journal.KindTurn, Status: journal.StatusDone}))
	}

	ids := make([]string, len(work.agents))
	for i, record := range work.agents {
		ids[i] = record.ID
	}

	report(ctx, r.agents.Resume(ctx, ids))

	turn := work.goal == "" && (work.turn || len(lost) > 0)
	report(ctx, ctx.SendMessage(messageType, work.notice(lost), true, sdk.SendMessageOptions{
		TriggerTurn: sdk.Bool(turn), DeliverAs: "followUp", Details: work.details(),
	}))

	if work.goal != "" {
		r.goal.Continue(ctx)
	}
}

// dismiss records the interrupted work as stopped and pauses the goal, so nothing continues until the user says so.
func (r *recovery) dismiss(ctx sdk.Context, work cutOff) {
	_, lose := r.jobs.Lose(ctx, work.jobs)
	err := errors.Join(lose, r.agents.Dismiss(ctx, work.agents))

	if work.turn {
		record := journal.Record{Kind: journal.KindTurn, Status: journal.StatusDone}
		err = errors.Join(err, ctx.AppendEntry(journal.EntryType, record))
	}

	text := "Interrupted work left stopped."

	if work.goal != "" {
		err = errors.Join(err, r.goal.Pause(ctx))
		text = "Interrupted work left stopped. /goal resume continues the goal."
	}

	report(ctx, err)
	ctx.Notify(text, "info")
}

// report shows err as a warning; nil shows nothing.
func report(ctx sdk.Context, err error) {
	if err != nil {
		ctx.Notify("pig-durable: "+err.Error(), "warning")
	}
}
