// Package ccsession ports the subset of the Node library cc-session-io 0.4.0 that the bridge uses: Claude Code session
// file paths, records and chained writes.
package ccsession

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	defaultVersion   = "2.1.83"
	defaultGitBranch = "HEAD"
	defaultModel     = "claude-sonnet-4-6"
	timestampLayout  = "2006-01-02T15:04:05.000Z"
)

// Options configures Create. Empty fields take the library's defaults.
type Options struct {
	ProjectPath, ClaudeDir, Cwd, GitBranch, Version, Model, SessionID string
}

// Session is one Claude Code session file. It holds unguarded mutable state and must be used from a single goroutine.
type Session struct {
	sessionID     string
	path          string
	records       []RawRecord
	pending       []RawRecord
	lastUUID      *string
	slug          string
	cwd           string
	version       string
	gitBranch     string
	model         string
	fileExists    bool
	nextTimestamp time.Time
}

// ID returns the session id.
func (s *Session) ID() string { return s.sessionID }

// Path returns the JSONL file path.
func (s *Session) Path() string { return s.path }

// LastUUID is the uuid of the record last added, "" when there is none.
func (s *Session) LastUUID() string {
	if s.lastUUID == nil {
		return ""
	}

	return *s.lastUUID
}

// Records returns saved records followed by pending ones.
func (s *Session) Records() []json.RawMessage {
	out := make([]json.RawMessage, 0, len(s.records)+len(s.pending))
	out = append(out, s.records...)

	return append(out, s.pending...)
}

// Create starts an empty session; nothing touches disk until Save.
func Create(o Options) (*Session, error) {
	if o.ProjectPath == "" {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return nil, errors.New("ccsession: create: project path is empty")
	}

	id := o.SessionID
	if id == "" {
		var err error

		id, err = randomUUID()
		if err != nil {
			return nil, fmt.Errorf("ccsession: create: %w", err)
		}
	}

	projectPath := NormalizeProjectPath(o.ProjectPath)

	cwd := projectPath
	if o.Cwd != "" {
		cwd = NormalizeProjectPath(o.Cwd)
	}

	slug, err := generateSlug()
	if err != nil {
		return nil, fmt.Errorf("ccsession: create: %w", err)
	}

	return &Session{
		sessionID: id, path: SessionPath(o.ClaudeDir, projectPath, id), slug: slug, cwd: cwd,
		version: orDefault(o.Version, defaultVersion), gitBranch: orDefault(o.GitBranch, defaultGitBranch),
		model: orDefault(o.Model, defaultModel), nextTimestamp: time.Now().UTC().Truncate(time.Millisecond),
	}, nil
}

// recordHead is the part of a record the chain check reads.
type recordHead struct {
	UUID       string  `json:"uuid"`
	ParentUUID *string `json:"parentUuid"`
	SessionID  string  `json:"sessionId"`
}

// Delete removes the session file and its companion directory.
func Delete(sessionID, projectPath, claudeDir string) error {
	if sessionID == "" || strings.ContainsAny(sessionID, `/\`) {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return fmt.Errorf("ccsession: delete: invalid session id %q", sessionID)
	}

	path := SessionPath(claudeDir, projectPath, sessionID)

	err := os.Remove(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("ccsession: delete: %w", err)
	}

	err = os.RemoveAll(strings.TrimSuffix(path, ".jsonl"))
	if err != nil {
		return fmt.Errorf("ccsession: delete: %w", err)
	}

	return nil
}
