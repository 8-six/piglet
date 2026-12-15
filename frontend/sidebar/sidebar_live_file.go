package sidebar

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// OverrideEnv names a file that replaces the per-session path; it lets a fixture stand in for the extension.
const OverrideEnv = "PIG_CRUSH_LIVE_FILE"

// Path is the live file of a session, <agentDir>/pig-crush/live/<hash of the session file>.json; "" when either is
// unknown.
func Path(agentDir, sessionFile string) string {
	if agentDir == "" || sessionFile == "" {
		return ""
	}

	sum := sha256.Sum256([]byte(sessionFile))

	return filepath.Join(agentDir, "pig-crush", "live", hex.EncodeToString(sum[:8])+".json")
}

// Reader parses a live file again only when its time or size changed. The zero value is ready.
type Reader struct {
	path    string
	modTime time.Time
	size    int64
	live    Live
	loaded  bool // a file was read since the path last had none
}

// Read returns the live state at path and whether it differs from the previous call's.
func (r *Reader) Read(path string) (Live, bool) {
	info, err := os.Stat(path)
	if path == "" || err != nil {
		had := r.loaded
		*r = Reader{path: path}

		return Live{}, had
	}

	if r.path == path && r.modTime.Equal(info.ModTime()) && r.size == info.Size() {
		return r.live, false
	}

	var live Live

	data, err := os.ReadFile(path) //nolint:gosec // the session's own live file or the fixture override
	if err == nil {
		_ = json.Unmarshal(data, &live) // malformed input keeps the zero value
	}

	*r = Reader{path: path, modTime: info.ModTime(), size: info.Size(), live: live, loaded: true}

	return live, true
}
