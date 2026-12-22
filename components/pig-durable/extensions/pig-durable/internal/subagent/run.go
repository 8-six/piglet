package subagent

import (
	"context"
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/permission"
	"github.com/8-six/truffle/extensions/pig-durable/internal/worktree"
)

// Snapshot copies the run's state.
func (r *Run) Snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()

	return Snapshot{
		ID: r.ID, Mode: r.Mode, Description: r.Description, Model: r.Model, Thinking: r.Thinking, Status: r.status,
		Started: r.started, Ended: r.ended, CurrentTool: r.currentTool, Turns: r.turns, MaxTurns: r.maxTurns,
		Tokens: r.tokens, Output: r.output, Prompt: r.Prompt, Result: r.result, Err: r.err,
		NotificationErr: r.notificationErr, Worktree: r.Worktree, Background: r.Background, SessionFile: r.sessionFile,
		Woken: r.woken,
	}
}

// Status is a run's lifecycle state.
type Status string

const (
	// Queued runs wait for a slot.
	Queued Status = "queued"
	// Running runs are executing.
	Running Status = "running"
	// Done runs finished with a report.
	Done Status = "done"
	// Failed runs ended with an error.
	Failed Status = "failed"
	// Stopped runs were stopped.
	Stopped Status = "stopped"
)

// Finished reports whether the run has ended.
func (s Status) Finished() bool { return s == Done || s == Failed || s == Stopped }

// Run is one subagent.
type Run struct {
	// ID is the run's ID, "<mode>-<n>".
	ID string
	// Mode is the subagent mode it runs.
	Mode        string
	Description string
	// Model is the model it runs; empty inherits.
	Model string
	// Thinking is the thinking level; empty inherits.
	Thinking string
	// Background runs report by message instead of to the waiting tool call. Promote sets it on a running foreground
	// run, so read it under mu (Snapshot does).
	Background bool
	// Depth is 1 for a subagent of the main session, more for nested ones.
	Depth int
	// Prompt is the task the run was given.
	Prompt string
	// Worktree is the run's worktree; nil when it works in the session's directory.
	Worktree *worktree.Worktree

	// Policy is enforced on the child's tool calls; ask becomes deny because no one can answer.
	Policy permission.Policy

	// mu guards the fields below.
	mu sync.Mutex

	// status is the run's state.
	status Status
	// started is when it began executing.
	started time.Time
	// ended is when it finished.
	ended time.Time

	// currentTool is the tool the child is running; empty between tools.
	currentTool string
	// tokens is the child's context size after its latest reply, and output the tokens it wrote in all its replies.
	tokens, output int
	// turns counts the child's turns.
	turns int
	// maxTurns is the turn limit.
	maxTurns int
	// wrapUpSent is set once the child was told to wrap up near the limit.
	wrapUpSent bool

	// result is the child's report.
	result string
	// err is why the run failed.
	err             error
	notificationErr error
	undelivered     bool

	// session is the child session.
	session *sdk.AgentSession
	// sessionID is its ID.
	sessionID string
	// sessionFile is its transcript file.
	sessionFile string

	// prompting is true while execute drives the session; an agent_start outside it means something else (a background
	// task's notification) woke the child.
	prompting bool
	// woken is set when something other than execute started a child turn.
	woken bool
	// done is closed when the run finishes.
	done chan struct{}
	// moved is closed when Promote moves the run to the background, so the waiting tool call returns.
	moved chan struct{}
	// stopRequest is set when a stop was asked for.
	stopRequest bool
}

// Snapshot is a consistent copy of a run's changing fields.
type Snapshot struct {
	// ID, Mode and Description are copied from the Run.
	ID, Mode, Description string
	// Model and Thinking are copied from the Run.
	Model, Thinking string

	// Status is the run's state.
	Status Status
	// Started and Ended are when it began and finished.
	Started, Ended time.Time
	// CurrentTool is the tool running now.
	CurrentTool string
	// Turns counts the child's turns.
	Turns int
	// MaxTurns is the turn limit, 0 for none.
	MaxTurns int
	// Tokens is the child's context size after its latest reply; Output counts what it wrote in all its replies.
	Tokens, Output int
	Prompt         string

	// Result is the report.
	Result string
	// Err is why it failed.
	Err             error
	NotificationErr error
	// Worktree is the run's worktree, if any.
	Worktree *worktree.Worktree
	// Background is copied from the Run.
	Background bool
	// SessionFile is the child's transcript.
	SessionFile string
	// Woken is copied from the Run.
	Woken bool
}

// Promote moves a running foreground run to the background: the tool call waiting on it returns, and the report
// arrives as a message when the run finishes. It reports whether the run was moved.
func (r *Run) Promote() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.Background || r.status.Finished() {
		return false
	}

	r.Background = true
	if r.moved != nil {
		closeDone(r.moved)
	}

	return true
}

// Elapsed is the run time so far, or in total once finished.
func (s Snapshot) Elapsed(now time.Time) time.Duration {
	switch {
	case s.Started.IsZero():
		return 0
	case !s.Ended.IsZero():
		return s.Ended.Sub(s.Started)
	default:
		return now.Sub(s.Started)
	}
}

// Wait returns a channel closed when the current prompt of the run finishes.
func (r *Run) Wait() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.done
}

// Fetch returns a snapshot and marks a finished report as collected.
func (r *Run) Fetch() Snapshot {
	snapshot := r.Snapshot()
	if snapshot.Status.Finished() {
		r.mu.Lock()
		r.undelivered = false
		r.mu.Unlock()
	}

	return snapshot
}

// discardWorktree removes the run's worktree, if it has one.
func (m *Manager) discardWorktree(run *Run) error {
	if run.Worktree != nil {
		return worktree.Remove(context.Background(), run.Worktree, true)
	}

	return nil
}

func (r *Run) begin() (*sdk.AgentSession, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.stopRequest || r.session == nil { // stopped, or removed, while it waited for a slot
		return nil, false
	}

	r.status, r.started, r.prompting = Running, time.Now(), true

	return r.session, true
}

// stop asks the run to stop and aborts its session; a finished run is left alone.
func (r *Run) stop() error {
	r.mu.Lock()

	session, status := r.session, r.status
	if !status.Finished() {
		r.stopRequest = true
	}

	r.mu.Unlock()

	if status.Finished() || session == nil {
		return nil
	}

	return session.Abort()
}

func (r *Run) needsDelivery() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.undelivered
}
