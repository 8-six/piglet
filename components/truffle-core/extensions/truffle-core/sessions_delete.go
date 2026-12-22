package trufflecore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// sessionsDelete removes one non-current session file and its truffle sidecars.
func sessionsDelete(ctx sdk.Context, id string) error {
	if id == "" {
		return errMissingSessionID
	}

	infos, err := sdk.SessionManagerList(ctx, ctx.Cwd(), nil, nil)
	if err != nil {
		return fmt.Errorf("list sessions: %w", err)
	}

	at := slices.IndexFunc(infos, func(info sdk.SessionInfo) bool { return info.ID == id })
	if at < 0 {
		return fmt.Errorf("%w %q", errNoSession, id)
	}

	path := filepath.Clean(infos[at].Path)

	err = sessionDeletable(id, path, currentSessionPath(ctx))
	if err != nil {
		return err
	}

	agentDir, err := sdk.AgentDir()
	if err != nil {
		return fmt.Errorf("delete session %q: find agent directory for sidecars: %w", id, err)
	}

	err = os.Remove(path)
	if err != nil {
		return fmt.Errorf("delete session %q: %w (%s)", id, err, deleteNote)
	}

	err = removeSessionSidecars(agentDir, path)
	if err != nil {
		return fmt.Errorf("session %q removed; clean its sidecars: %w (%s)", id, err, deleteNote)
	}

	return nil
}

// sessionDeletable refuses the current session and any path that is not a regular .jsonl file directly in the
// workspace session directory, filepath.Dir(current).
func sessionDeletable(id, path, current string) error {
	if current == "" {
		return fmt.Errorf("delete session %q: %w (%s)", id, errUnknownCurrentFile, deleteNote)
	}

	dir := filepath.Dir(current)
	clean := filepath.Clean(path)

	if clean == filepath.Clean(current) {
		return fmt.Errorf("%w %q", errCurrentSession, id)
	}

	if filepath.Dir(clean) != dir || !strings.HasSuffix(filepath.Base(clean), ".jsonl") {
		return fmt.Errorf("%w: session %q at %s, directory %s (%s)",
			errUnsafeSessionPath, id, clean, dir, deleteNote)
	}

	info, err := os.Lstat(clean)
	if err != nil {
		return fmt.Errorf("delete session %q: %w (%s)", id, err, deleteNote)
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: session %q at %s (%s)", errNonRegularSession, id, clean, deleteNote)
	}

	return nil
}

// removeSessionSidecars removes the session's live file and its .items directory.
func removeSessionSidecars(agentDir, sessionPath string) error {
	live := livePath(agentDir, sessionPath)

	var errs []error

	if live != "" {
		err := os.Remove(live)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("remove live file %s: %w", live, err))
		}

		dir := itemsDir(live)

		err = os.RemoveAll(dir)
		if err != nil {
			errs = append(errs, fmt.Errorf("remove live items %s: %w", dir, err))
		}
	}

	return errors.Join(errs...)
}
