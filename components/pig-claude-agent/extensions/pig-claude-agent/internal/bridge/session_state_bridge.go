package bridge

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Per-session state (index.ts "Session persistence").

// sessionStateFor returns the mirror for piSessionID, or nil when it has none.
func (b *Bridge) sessionStateFor(piSessionID string) *SessionState {
	if piSessionID == "" {
		return nil
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if !b.loaded[piSessionID] {
		b.known[piSessionID] = true
		b.loaded[piSessionID] = true

		stored, rejected, err := LoadSessionState(b.deps.AgentDir, piSessionID)
		if err != nil {
			b.debugf("session state: %s: %v", piSessionID, err)
		}

		if rejected != "" {
			b.diagDump(
				"session_state_rejected",
				map[string]any{"piSessionId": piSessionID, keyMessage: "Rejected persisted Claude session state: " + rejected},
			)
		}

		if stored != nil {
			b.sessions[piSessionID] = stored
		}
	}

	return b.sessions[piSessionID]
}

// setSessionStateFor replaces (or plants) the mirror; nil removes it.
func (b *Bridge) setSessionStateFor(piSessionID string, state *SessionState) {
	if piSessionID == "" {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.known[piSessionID] = true

	b.loaded[piSessionID] = true
	if state == nil {
		delete(b.sessions, piSessionID)
	} else {
		b.sessions[piSessionID] = state
	}
}

// inheritSessionState plants the parent's mirror, dirty, for a pi fork or clone, so its first turn forks the parent's
// Claude Code session instead of importing pi's history.
func (b *Bridge) inheritSessionState(parentFile, piSessionID string) error {
	f, err := os.Open(filepath.Clean(parentFile))
	if err != nil {
		// pi writes a session file at its first message, so a parent without one has no state.
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}

		return err
	}
	defer func() { _ = f.Close() }()

	r := bufio.NewReader(f)

	line, err := r.ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return fmt.Errorf("read %s: %w", parentFile, errNoSessionHeader)
	}

	var header struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	}
	if json.Unmarshal(line, &header) != nil || header.Type != "session" || header.ID == "" {
		return fmt.Errorf("read %s: %w", parentFile, errNoSessionHeader)
	}

	parent := b.sessionStateFor(header.ID)
	if parent == nil {
		return nil
	}

	inherited := *parent
	inherited.Recording = parent.Copy()
	inherited.DirtyTail = true
	b.setSessionStateFor(piSessionID, &inherited)
	b.debugf(
		"session_start:fork: inherited %s from piSession=%s into piSession=%s",
		short(parent.CCSessionID),
		header.ID,
		piSessionID,
	)

	return nil
}

// markRebuildForSession records that pi rewrote piSessionID's history (compact, tree): its mirror's tail is dirty and
// parked queries built from it go stale. Other sessions' mirrors are untouched; an unattributed rewrite marks nothing.
func (b *Bridge) markRebuildForSession(piSessionID, event string) {
	state := b.sessionStateFor(piSessionID)
	b.mu.Lock()
	if state != nil {
		state.DirtyTail = true
	}

	if piSessionID != "" {
		b.historyRewritten[piSessionID] = struct{}{}
	}

	b.armStaleContextsLocked()
	b.mu.Unlock()

	if state == nil {
		b.debugf("%s: history rewritten, no session to mark yet piSession=%s", event, orNone(piSessionID))

		return
	}

	b.debugf("%s: marking dirtyTail on session %s piSession=%s", event, short(state.CCSessionID), piSessionID)
}

func (b *Bridge) armStaleContextsLocked() {
	for c := range b.contexts {
		if _, ok := b.historyRewritten[c.piSessionID]; ok && c.piSessionID != "" {
			c.historyStale = true
		}
	}
}

// shortIDLength is how many leading characters of a session id the logs show.
const shortIDLength = 8

func short(id string) string {
	if len(id) > shortIDLength {
		return id[:shortIDLength]
	}

	return id
}
