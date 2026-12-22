package subagent

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/8-six/truffle/extensions/pig-durable/internal/permission"
)

// Handoff tells a child session's own pig-agents instance what it is.
type Handoff struct {
	RunID string `json:"runId"`
	Mode  string `json:"mode"`
	// Depth is 1 for a subagent of the main session, 2 for one of its subagents, and so on.
	Depth int `json:"depth"`
	// Policy are the permission rules the child applies, ask counting as deny.
	Policy permission.Policy `json:"policy"`
}

// TranscriptDir is where subagent transcripts live: apart from the user's sessions, so that --continue and /resume
// never open a subagent's.
func TranscriptDir(agentDir string) string {
	return filepath.Join(agentDir, "pig-durable", "sessions")
}

// HandoffDir is where handoff files live: `<agent dir>/pig-agents/agents/children`.
func HandoffDir(agentDir string) string {
	if agentDir == "" {
		agentDir = os.TempDir()
	}

	return filepath.Join(agentDir, "pig-agents", "agents", "children")
}

// handoffPath is the handoff file of sessionID in dir; false for an ID that could escape dir.
func handoffPath(dir, sessionID string) (string, bool) {
	if sessionID == "" || strings.ContainsAny(sessionID, `/\`) || strings.Contains(sessionID, "..") {
		return "", false
	}

	return filepath.Join(dir, sessionID+".json"), true
}

const (
	handoffDirMode  = 0o700
	handoffFileMode = 0o600
)

var errInvalidSessionID = errors.New("invalid session id")

// WriteHandoff stores h for the child session sessionID.
func WriteHandoff(dir, sessionID string, h Handoff) error {
	path, ok := handoffPath(dir, sessionID)
	if !ok {
		return errInvalidSessionID
	}

	data, err := json.Marshal(h)
	if err != nil {
		return err
	}

	err = os.MkdirAll(dir, handoffDirMode)
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, handoffFileMode)
}

// ReadHandoff returns the handoff of sessionID; ok is false when the session is not a pig-agents child.
func ReadHandoff(dir, sessionID string) (Handoff, bool, error) {
	var h Handoff

	path, ok := handoffPath(dir, sessionID)
	if !ok {
		return h, false, nil
	}

	data, err := os.ReadFile(path) //nolint:gosec // handoffPath rejects session IDs that can escape the supplied directory
	if errors.Is(err, fs.ErrNotExist) {
		return h, false, nil
	}

	if err != nil {
		return h, false, err
	}

	err = json.Unmarshal(data, &h)
	if err != nil {
		return h, false, err
	}

	return h, true, nil
}

// RemoveHandoff deletes the handoff of sessionID.
func RemoveHandoff(dir, sessionID string) {
	if path, ok := handoffPath(dir, sessionID); ok {
		_ = os.Remove(path) // best-effort cleanup; the file may already be gone
	}
}
