package bridge

import (
	"fmt"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccsession"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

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
			SessionID: state.CCSessionID, TargetSessionID: r.target, Created: true, ForkAt: cut.UUID,
			Recorded: recorded, State: state, Path: "fork",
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
		Digests: append(recorded.Digests, suffix.Digests...), UUIDs: append(recorded.UUIDs, suffix.UUIDs...),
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

// verifyWrittenSession sanity-checks the file just written.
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
