package bridge

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccsession"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/digest"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/trace"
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
// full import otherwise. promptDigest is the provider's system prompt append; a change takes a full import, the only
// path on which CC records a new one. host may be nil, in which case verification warnings only reach the logs.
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
		SessionID:       state.CCSessionID,
		TargetSessionID: state.CCSessionID,
		Recorded:        state.Copy(),
		State:           state,
		Path:            "reuse",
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

// dropMissingTranscript forgets a mirror whose Claude Code transcript is gone, so the history is imported anew. It
// returns the state to sync from (nil once dropped) and whether the transcript was missing.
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

// classifySync picks the row of the decision table for one sync.
func classifySync(
	piSessionID string, state *SessionState, compared Comparison, priors int, modelID string,
	promptChanged, cwdChanged bool,
) syncRow {
	switch {
	case piSessionID == "":
		return rowUnattributed
	case state == nil && priors > 0:
		return rowNoState
	case state == nil:
		return rowCleanStart
	case state.Model != modelID || promptChanged:
		return rowModelOrPrompt
	case cwdChanged:
		return rowRebuild
	default:
		return classifyHistory(state, compared, priors)
	}
}

// classifyHistory picks the row for a session whose model, prompt and cwd are unchanged, from how its recording
// compares with pi's history.
func classifyHistory(state *SessionState, compared Comparison, priors int) syncRow {
	switch {
	case compared.Equal && !state.DirtyTail:
		return rowReuse
	case compared.CutCount == 0:
		return rowRebuild
	case compared.CutCount == priors:
		return rowFork
	default:
		return rowPrefixWrite
	}
}

// syncReason names why a sync took its row, for the debug log and the trace.
func syncReason(
	piSessionID string, state *SessionState, compared Comparison, row syncRow, modelID string, missingFile, promptChanged,
	cwdChanged bool,
) string {
	switch {
	case piSessionID == "":
		return "unattributed-history"
	case missingFile:
		return "missing-transcript"
	case state == nil:
		return "no-state"
	case state.Model != modelID:
		return "model-changed"
	case promptChanged:
		return "prompt-changed"
	case cwdChanged:
		return "cwd-changed"
	case row == rowReuse:
		return "equal-digests"
	case state.DirtyTail && compared.Equal:
		return "dirty-tail"
	default:
		return "history-difference"
	}
}

// keepPrefix writes the new session from the part of the old transcript up to the cut: a fork when the cut is the whole
// prior history, otherwise the prefix plus an import of the rest.
func (r *syncRun) keepPrefix(row syncRow) (syncOutcome, error) {
	state := r.state

	transcript, err := ccsession.ReadTranscript(state.CCSessionID, state.Cwd, r.claudeDir)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	cut, err := ResolveRecordingCut(transcript, state.Recording, r.compared.CutCount)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	recorded := state.Prefix(r.compared.CutCount)

	if row == rowFork {
		r.decision("fork", r.target)

		return syncOutcome{fork: &SyncResult{
			SessionID:       state.CCSessionID,
			TargetSessionID: r.target,
			Created:         true,
			ForkAt:          cut.UUID,
			Recorded:        recorded,
			State:           state,
			Path:            "fork",
		}}, nil
	}

	rest := r.priors[r.compared.CutCount:]
	replaced := transcript[cut.Index+1:]

	results, err := RecordedToolResults(replaced, state.Digests, rest)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	carried := convert.CollectCarriedAttachments(rawRecords(replaced))

	suffix, err := ImportHistory(r.session, rest, r.custom, carried, results)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	recorded = Recording{
		Digests:  append(recorded.Digests, suffix.Digests...),
		UUIDs:    append(recorded.UUIDs, suffix.UUIDs...),
		Cuttable: append(recorded.Cuttable, suffix.Cuttable...),
	}

	records, err := ccsession.SavePrefixSession(r.session, transcript[:cut.Index+1], cut.UUID)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	return syncOutcome{recorded: recorded, records: records, path: "prefix-write"}, nil
}

// rebuild imports the whole prior history into the new session; nothing of the old recording is kept.
func (r *syncRun) rebuild() (syncOutcome, error) {
	// Nothing is kept, but the old transcript's @file expansions and tool results still belong to messages pi kept
	// unchanged.
	var (
		transcript []ccsession.Record
		digests    []string
	)

	if r.state != nil {
		var err error

		transcript, err = ccsession.ReadTranscript(r.state.CCSessionID, r.state.Cwd, r.claudeDir)
		if err != nil {
			return syncOutcome{}, fmt.Errorf("sync: %w", err)
		}

		digests = r.state.Digests
	}

	results, err := RecordedToolResults(transcript, digests, r.priors)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	recorded, err := ImportHistory(
		r.session, r.priors, r.custom, convert.CollectCarriedAttachments(rawRecords(transcript)), results,
	)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	err = r.session.Save()
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: save session %s: %w", short(r.target), err)
	}

	outcome := syncOutcome{recorded: recorded, records: len(r.session.Records()), path: "rebuild"}
	if outcome.records == 0 {
		outcome.path = "clean-start"
	}

	return outcome, nil
}

// verifyWrittenSession sanity-checks the file just written. It warns instead of failing: Claude Code may be more
// tolerant than our checks.
func (b *Bridge) verifyWrittenSession(host Host, jsonlPath, sessionID string, recordCount int, cwd string) {
	for _, msg := range ccsession.VerifyWrittenSession(jsonlPath, sessionID, recordCount) {
		b.debugf("WARNING session verify: %s", msg)

		cfgDir := envOr("CLAUDE_CONFIG_DIR", "(unset)")

		hint := " (rerun with debug enabled to capture a debug log)"
		if b.deps.Debug {
			hint = " and attach the debug log"
		}

		if host != nil {
			host.Notify(fmt.Sprintf("Session file issue: %s\ncwd=%s realpath=%s CLAUDE_CONFIG_DIR=%s\n"+
				"Please copy and paste this message into a new issue at https://github.com/balcsida/pig-claude-bridge/issues/new%s",
				msg, cwd, safeRealpath(cwd), cfgDir, hint), "warning")
		}

		b.diagDump(
			"session_verify_fail",
			map[string]any{
				"msg": msg, "jsonlPath": jsonlPath, keyCwd: cwd, "realpath": safeRealpath(cwd), "claudeConfigDir": cfgDir,
			},
		)
	}
}

func envOr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}

	return fallback
}

func safeRealpath(p string) string {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "<failed: " + err.Error() + ">"
	}

	return r
}

// debugSessionPaths logs where a session file was just written, to catch pi and Claude Code disagreeing about the
// project directory (symlinks, CLAUDE_CONFIG_DIR).
func (b *Bridge) debugSessionPaths(label, cwd, jsonlPath string) {
	if !b.deps.Debug {
		return
	}

	realCwd := safeRealpath(cwd)
	size := ""

	exists := false

	st, err := os.Stat(jsonlPath)
	if err == nil {
		exists, size = true, fmt.Sprintf(" size=%d", st.Size())
	}

	b.debugf("%s: cwd=%s", label, cwd)

	if realCwd != cwd {
		b.debugf("%s: realpath(cwd)=%s (DIFFERS — symlink-resolved path is what CC uses)", label, realCwd)
	}

	b.debugf("%s: jsonlPath=%s", label, jsonlPath)
	b.debugf("%s: fileExists=%t%s", label, exists, size)
	b.debugf(
		"%s: env.CLAUDE_CONFIG_DIR=%s HOME=%s", label, envOr("CLAUDE_CONFIG_DIR", "(unset)"), envOr("HOME", "(unset)"),
	)
}
