package bridge

import (
	"errors"
	"fmt"
	"os"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccsession"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/digest"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/trace"
)

// SyncResult is the outcome of syncSharedSession (index.ts SyncResult).
type SyncResult struct {
	// SessionID is the Claude Code session to resume, "" for a fresh launch.
	SessionID string
	// TargetSessionID is the session the query writes: SessionID when reused, else the one this sync minted (a fork's
	// target, a prewritten import, a clean start).
	TargetSessionID string
	Created         bool
	// ForkAt is the uuid to fork SessionID at into TargetSessionID; "" otherwise.
	ForkAt   string
	Recorded Recording
	// State is the identity token of the mirror this sync read, retained until progress or completion commits this
	// query; nil when the session had none.
	State *SessionState
	// Path is the decision, for the debug log and tests: reuse, fork, prefix-write, rebuild or clean-start.
	Path string
}

// turnStart is the index of the first message of the current user turn: the trailing run of user messages not yet
// written into the Claude Code session.
func turnStart(messages []map[string]any) int {
	i := len(messages)
	for i > 0 && messages[i-1]["role"] == kindUser {
		i--
	}

	return i
}

func rawRecords(records []ccsession.Record) []ccsession.RawRecord {
	out := make([]ccsession.RawRecord, len(records))
	for i, r := range records {
		out[i] = r.Raw
	}

	return out
}

// syncRow is the decision a sync took, numbered as the TypeScript's table of rows.
type syncRow int

const (
	rowUnattributed  syncRow = 0 // the call names no pi session: always a full import
	rowCleanStart    syncRow = 1 // no state and no prior messages
	rowNoState       syncRow = 2 // no state but prior messages to import
	rowModelOrPrompt syncRow = 3 // the model or the system prompt append changed
	rowReuse         syncRow = 4 // the recording equals pi's history
	rowRebuild       syncRow = 5 // nothing of the recording is kept
	rowFork          syncRow = 6 // the cut is the whole prior history
	rowPrefixWrite   syncRow = 7 // the cut is shorter than the prior history
)

// syncRun is one sync in flight: what its decisions and its two write paths share.
type syncRun struct {
	b         *Bridge
	state     *SessionState
	priors    []map[string]any
	custom    map[string]string
	claudeDir string
	compared  Comparison
	session   *ccsession.Session
	target    string
	decision  func(path, after string)
}

// syncOutcome is how a write path ended: the recording, the records written, the decision's name, and for a fork the
// finished result.
type syncOutcome struct {
	recorded Recording
	records  int
	path     string
	fork     *SyncResult
}

// syncSharedSession compares pi's values with the session's recording, then keeps Claude Code's own records up to the
// last valid cut: reuse when equal, fork when the cut is the whole prior history, a prefix write when it is shorter, a
// full import otherwise.
func (b *Bridge) syncSharedSession(
	host Host, piSessionID string, messages []map[string]any, custom map[string]string, cwd, modelID, promptDigest string,
) (SyncResult, error) {
	history := convert.NonSystemMessages(anySlice(messages))
	priors := history[:turnStart(history)]

	unlock := b.lockSync(piSessionID)
	defer unlock()

	claudeDir := b.accountDir(piSessionID) // pigpen: account profiles
	before := b.sessionStateFor(piSessionID)

	priorDigests, err := digest.Messages(priors)
	if err != nil {
		return SyncResult{}, fmt.Errorf("sync: %w", err)
	}

	compared := Comparison{}
	if before != nil {
		compared = CompareHistory(priorDigests, before.Recording)
	}

	state, missingFile, err := b.dropMissingTranscript(piSessionID, claudeDir, before)
	if err != nil {
		return SyncResult{}, err
	}

	row, reason := b.planSync(piSessionID, state, compared, len(priors), cwd, modelID, promptDigest, missingFile)

	decision := b.syncDecisionLogger(piSessionID, before, compared, len(priors), row, reason)

	if row == rowReuse {
		decision("reuse", state.CCSessionID)

		return reuseResult(state), nil
	}

	session, err := ccsession.Create(ccsession.Options{ProjectPath: cwd, Model: modelID, ClaudeDir: claudeDir})
	if err != nil {
		return SyncResult{}, fmt.Errorf("sync: create session: %w", err)
	}

	run := &syncRun{
		b: b, state: state, priors: priors, custom: custom, claudeDir: claudeDir, compared: compared,
		session: session, target: session.ID(), decision: decision,
	}

	var outcome syncOutcome
	if row == rowFork || row == rowPrefixWrite {
		outcome, err = run.keepPrefix(row)
	} else {
		outcome, err = run.rebuild()
	}

	if err != nil {
		return SyncResult{}, err
	}

	return run.finish(host, cwd, outcome), nil
}

// reuseResult is the sync result of a session whose recording already equals pi's history.
func reuseResult(state *SessionState) SyncResult {
	return SyncResult{
		SessionID: state.CCSessionID, TargetSessionID: state.CCSessionID, Recorded: state.Copy(), State: state,
		Path: "reuse",
	}
}

// finish verifies and logs the written session and builds the sync result. A fork's result is already complete.
func (r *syncRun) finish(host Host, cwd string, outcome syncOutcome) SyncResult {
	if outcome.fork != nil {
		return *outcome.fork
	}

	if outcome.records > 0 {
		r.b.verifyWrittenSession(host, r.session.Path(), r.target, outcome.records, cwd)
	}

	r.decision(outcome.path, r.target)
	r.b.debugSessionPaths(short(r.target), cwd, r.session.Path())

	resume := ""
	if outcome.records > 0 {
		resume = r.target
	}

	return SyncResult{
		SessionID: resume, TargetSessionID: r.target, Created: true, Recorded: outcome.recorded, State: r.state,
		Path: outcome.path,
	}
}

// planSync decides what a sync does for a session and names why.
func (b *Bridge) planSync(
	piSessionID string, state *SessionState, compared Comparison, priors int, cwd, modelID, promptDigest string,
	missingFile bool,
) (row syncRow, reason string) {
	promptChanged := state != nil && state.PromptDigest != promptDigest
	if promptChanged {
		b.debugf("sync: system prompt append changed; importing pi history piSession=%s", piSessionID)
	}

	cwdChanged := state != nil && safeRealpath(state.Cwd) != safeRealpath(cwd)
	row = classifySync(piSessionID, state, compared, priors, modelID, promptChanged, cwdChanged)
	reason = syncReason(piSessionID, state, compared, row, modelID, missingFile, promptChanged, cwdChanged)

	return row, reason
}

// anySlice widens the messages for the conversion helpers that take any.
func anySlice(messages []map[string]any) []any {
	all := make([]any, len(messages))
	for i, m := range messages {
		all[i] = m
	}

	return all
}

// syncDecisionLogger returns the function that logs and traces the path a sync took.
func (b *Bridge) syncDecisionLogger(
	piSessionID string, before *SessionState, compared Comparison, priors int, row syncRow, reason string,
) func(path, after string) {
	return func(path, after string) {
		from := valueNone
		if before != nil {
			from = before.CCSessionID
		}

		b.debugf("syncResult: path=%s sessionId=%s from=%s priors=%d commonPrefix=%d cutCount=%d row=%d reason=%s "+
			"piSession=%s", path, after, from, priors, compared.CommonPrefix, compared.CutCount, row, reason,
			orNone(piSessionID))
		trace.Event("decision", map[string]any{
			"piSession": piSessionID, keyPath: path, "ccSession": after, "from": from,
			"commonPrefix": compared.CommonPrefix, "cutCount": compared.CutCount, keyReason: reason,
		})
	}
}

// dropMissingTranscript forgets a mirror whose Claude Code transcript is gone, so the history is imported anew.
func (b *Bridge) dropMissingTranscript(
	piSessionID, claudeDir string, state *SessionState,
) (kept *SessionState, missing bool, err error) {
	if state == nil {
		return nil, false, nil
	}

	_, statErr := os.Stat(ccsession.SessionPath(claudeDir, state.Cwd, state.CCSessionID))
	if statErr == nil {
		return state, false, nil
	}

	if !errors.Is(statErr, os.ErrNotExist) {
		return nil, false, fmt.Errorf("sync: %w", statErr)
	}

	b.debugf("sync: missing transcript %s in recorded cwd=%s; importing pi history", state.CCSessionID, state.Cwd)
	b.setSessionStateFor(piSessionID, nil)

	deleteErr := DeleteSessionState(b.deps.AgentDir, piSessionID)
	if deleteErr != nil {
		b.debugf("sync: delete persisted state: %v", deleteErr)
	}

	return nil, true, nil
}
