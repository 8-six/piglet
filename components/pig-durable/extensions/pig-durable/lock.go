package pigdurable

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// lockSession takes the lock of the session file under dir, so two processes on one session do not both resume its
// work. held is false when another process has it. The lock ends with release or with the process.
func lockSession(dir, sessionFile string) (release func(), held bool, err error) {
	err = os.MkdirAll(dir, settingsDirMode)
	if err != nil {
		return nil, false, err
	}

	key := sha256.Sum256([]byte(sessionFile))

	//nolint:gosec // the name is a hash under the extension's own directory
	f, err := os.OpenFile(filepath.Join(dir, hex.EncodeToString(key[:16])), os.O_CREATE|os.O_RDWR, settingsMode)
	if err != nil {
		return nil, false, err
	}

	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		_ = f.Close() // nothing was written

		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, false, nil
		}

		return nil, false, err
	}

	return func() { _ = f.Close() }, true, nil // closing drops the lock
}
