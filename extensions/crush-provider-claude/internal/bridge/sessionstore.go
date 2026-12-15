package bridge

// Port of pi-claude-bridge src/session-store.ts: the persisted pointer from a pi session to the Claude Code session its
// turns run on, so a restart or /reload forks that session at its last valid cut instead of importing pi's history.

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf16"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/config"
)

const stateFormatVersion = 1

// SessionState mirrors the Claude Code conversation one pi session's turns run on.
type SessionState struct {
	Recording

	CCSessionID string
	Cwd         string
	Model       string
	// PromptDigest is the digest of the system prompt append CC recorded for this session, which it replays on every
	// resume until a full import.
	PromptDigest string
	// DirtyTail: the recording may not cover the tail of the file (an abort, a discard, a loaded pointer), so the next
	// sync compares content rather than reusing.
	DirtyTail bool
}

func sessionsDir(agentDir string) string { return filepath.Join(config.StateDir(agentDir), "sessions") }

// utf16UnitBytes is the size of one UTF-16 code unit.
const utf16UnitBytes = 2

// stateFileName hashes the pi session id as the TypeScript does (sha256 over UTF-16LE).
func stateFileName(piSessionID string) string {
	units := utf16.Encode([]rune(piSessionID))

	buf := make([]byte, utf16UnitBytes*len(units))
	for i, u := range units {
		binary.LittleEndian.PutUint16(buf[utf16UnitBytes*i:], u)
	}

	sum := sha256.Sum256(buf)

	return "s-" + hex.EncodeToString(sum[:]) + ".json"
}

func statePath(agentDir, piSessionID string) string {
	return filepath.Join(sessionsDir(agentDir), stateFileName(piSessionID))
}

type storedState struct {
	Version      int       `json:"version"`
	CCSessionID  string    `json:"ccSessionId"`
	Cwd          string    `json:"cwd"`
	Model        string    `json:"model"`
	PromptDigest string    `json:"promptDigest"`
	Digests      []string  `json:"digests"`
	UUIDs        []*string `json:"uuids"`
	Cuttable     []bool    `json:"cuttable"`
}

// LoadSessionState reads the persisted state for piSessionID: nil with no error when there is none, nil with a reason
// when the file is rejected (invalid, another version), the state marked dirty otherwise. An I/O error is returned as
// is.
func LoadSessionState(agentDir, piSessionID string) (state *SessionState, rejected string, err error) {
	data, err := os.ReadFile(statePath(agentDir, piSessionID))
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", nil
	}

	if err != nil {
		return nil, "", fmt.Errorf("read session state: %w", err)
	}

	state, rejected = decodeSessionState(data)

	return state, rejected, nil
}

// decodeSessionState turns the stored bytes into a dirty state, or says why they are rejected.
func decodeSessionState(data []byte) (state *SessionState, rejected string) {
	var raw map[string]json.RawMessage

	err := json.Unmarshal(data, &raw)
	if err != nil {
		if _, ok := errors.AsType[*json.SyntaxError](err); ok {
			return nil, "invalid JSON"
		}

		return nil, "expected an object"
	}

	if raw == nil {
		return nil, "expected an object"
	}

	if reason := checkStoredFields(raw); reason != "" {
		return nil, reason
	}

	var stored storedState

	err = json.Unmarshal(data, &stored)
	if err != nil || stored.Digests == nil || stored.UUIDs == nil || stored.Cuttable == nil {
		return nil, "digests, uuids, and cuttable must be arrays"
	}

	rec, err := stored.recording()
	if err != nil {
		return nil, err.Error()
	}

	return &SessionState{
		CCSessionID:  stored.CCSessionID,
		Cwd:          stored.Cwd,
		Model:        stored.Model,
		PromptDigest: stored.PromptDigest,
		Recording:    rec,
		DirtyTail:    true,
	}, ""
}

// recording builds the recording the file holds, or says why it breaks the slot invariants.
func (st storedState) recording() (Recording, error) {
	rec := Recording{Digests: st.Digests, UUIDs: make([]string, len(st.UUIDs)), Cuttable: st.Cuttable}
	for i, u := range st.UUIDs {
		if u == nil {
			continue
		}

		if *u == "" {
			return Recording{}, fmt.Errorf("%w: slot %d", ErrInvalidRecording, i)
		}

		rec.UUIDs[i] = *u
	}

	return rec, rec.Validate()
}

// checkStoredFields returns why the stored object lacks a required field, or "" when all are well formed.
func checkStoredFields(raw map[string]json.RawMessage) string {
	if _, ok := raw["version"]; !ok {
		return "missing version"
	}

	var version int
	if json.Unmarshal(raw["version"], &version) != nil || version != stateFormatVersion {
		return fmt.Sprintf("unsupported version; expected %d", stateFormatVersion)
	}

	for _, key := range []string{keyCCSessionID, keyCwd, keyModel, keyPromptDigest, "digests", "uuids", "cuttable"} {
		if _, ok := raw[key]; !ok {
			return "missing " + key
		}
	}

	for _, key := range []string{keyCCSessionID, keyCwd, keyModel, keyPromptDigest} {
		var s string
		if json.Unmarshal(raw[key], &s) != nil {
			return key + " must be a string"
		}

		if s == "" {
			return key + " must not be empty"
		}
	}

	return ""
}

// SaveSessionState writes state atomically (a fresh temp file renamed over the target), readable by the user only.
func SaveSessionState(agentDir, piSessionID string, state SessionState) error {
	for key, v := range map[string]string{
		keyCCSessionID: state.CCSessionID, keyCwd: state.Cwd, keyModel: state.Model, keyPromptDigest: state.PromptDigest,
	} {
		if v == "" {
			return fmt.Errorf("save session state: %s: %w", key, errEmptyKey)
		}
	}

	err := state.Validate()
	if err != nil {
		return err
	}

	stored := storedState{
		Version: stateFormatVersion, CCSessionID: state.CCSessionID, Cwd: state.Cwd, Model: state.Model,
		PromptDigest: state.PromptDigest, Digests: state.Digests, UUIDs: make([]*string, len(state.UUIDs)),
		Cuttable: state.Cuttable,
	}
	for i := range state.UUIDs {
		if state.UUIDs[i] != "" {
			u := state.UUIDs[i]
			stored.UUIDs[i] = &u
		}
	}

	contents, err := json.Marshal(stored)
	if err != nil {
		return fmt.Errorf("encode session state: %w", err)
	}

	return writeFileAtomic(sessionsDir(agentDir), statePath(agentDir, piSessionID), contents)
}

// writeFileAtomic writes contents to a fresh temp file in dir, readable by the user only, and renames it to target.
func writeFileAtomic(dir, target string, contents []byte) error {
	err := os.MkdirAll(dir, stateDirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	//nolint:gosec // G302: the CLI's own file mode stays, so Claude Code can read it
	err = os.Chmod(dir, stateDirMode)
	if err != nil {
		return fmt.Errorf("restrict %s: %w", dir, err)
	}

	tmp := filepath.Join(dir, "."+newUUID()+".tmp")

	f, err := os.OpenFile(filepath.Clean(tmp), os.O_WRONLY|os.O_CREATE|os.O_EXCL, stateFileMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", tmp, err)
	}

	_, err = f.Write(contents)
	if err != nil {
		_ = f.Close()      // nothing to do if close fails during teardown
		_ = os.Remove(tmp) // best-effort cleanup; the file may already be gone

		return fmt.Errorf("write %s: %w", tmp, err)
	}

	err = f.Close()
	if err != nil {
		_ = os.Remove(tmp) // best-effort cleanup; the file may already be gone

		return fmt.Errorf("close %s: %w", tmp, err)
	}

	err = os.Chmod(tmp, stateFileMode)
	if err != nil {
		_ = os.Remove(tmp) // best-effort cleanup; the file may already be gone

		return fmt.Errorf("restrict %s: %w", tmp, err)
	}

	err = os.Rename(tmp, target)
	if err != nil {
		return fmt.Errorf("replace %s: %w", target, err)
	}

	return nil
}

// Modes of the persisted session pointers: the user alone reads them.
const (
	stateDirMode  os.FileMode = 0o700
	stateFileMode os.FileMode = 0o600
)

// DeleteSessionState removes the persisted state; a missing file is fine.
func DeleteSessionState(agentDir, piSessionID string) error {
	err := os.Remove(statePath(agentDir, piSessionID))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete session state: %w", err)
	}

	return nil
}
