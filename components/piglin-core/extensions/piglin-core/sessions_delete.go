package piglincore

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// sessionsDelete removes one non-current session file.
func sessionsDelete(ctx sdk.Context, id string) error {
	if id == "" {
		return errMissingSessionID
	}

	target, err := sessionPath(ctx, id)
	if err != nil {
		return err
	}

	path := filepath.Clean(target)

	err = sessionDeletable(id, path, currentSessionPath(ctx))
	if err != nil {
		return err
	}

	err = os.Remove(path)
	if err != nil {
		return fmt.Errorf("delete session %q: %w (%s)", id, err, deleteNote)
	}

	return nil
}

// sessionDeletable refuses the current session and anything but a .jsonl file in the session directory
// or in one beside it.
func sessionDeletable(id, path, current string) error {
	if current == "" {
		return fmt.Errorf("delete session %q: %w (%s)", id, errUnknownCurrentFile, deleteNote)
	}

	dir := filepath.Dir(current)
	clean := filepath.Clean(path)

	if clean == filepath.Clean(current) {
		return fmt.Errorf("%w %q", errCurrentSession, id)
	}

	if !sameStore(filepath.Dir(clean), dir) || !strings.HasSuffix(filepath.Base(clean), ".jsonl") {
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
