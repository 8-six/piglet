package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/config"
)

// debugf appends a timestamped line to the debug log when Deps.Debug is set. Failures to write are ignored: logging
// must never fail a turn.
func (b *Bridge) debugf(format string, args ...any) {
	if !b.deps.Debug {
		return
	}

	line := fmt.Sprintf("[%s] %s\n", b.deps.Now().UTC().Format("2006-01-02T15:04:05.000Z"), fmt.Sprintf(format, args...))
	_ = appendLog(config.DebugLogPath(b.deps.AgentDir), []byte(line)) // the debug log is best effort
}

// appendLog appends data to the log at path, creating its directory and the file private to the user.
func appendLog(path string, data []byte) error {
	//nolint:gosec // G703: the path comes from the agent directory, not from untrusted input
	err := os.MkdirAll(filepath.Dir(path), logDirMode)
	if err != nil {
		return fmt.Errorf("create log directory for %s: %w", path, err)
	}

	//nolint:gosec // G703: the path comes from the agent directory, not from untrusted input
	f, err := os.OpenFile(filepath.Clean(path), os.O_APPEND|os.O_CREATE|os.O_WRONLY, logFileMode)
	if err != nil {
		return fmt.Errorf("open log %s: %w", path, err)
	}

	_, writeErr := f.Write(data)
	closeErr := f.Close()

	return errors.Join(writeErr, closeErr)
}

// cliDebugOptions returns the file the Claude CLI should write its own debug log to and the handler that forwards its
// stderr lines into the bridge log, or "" and nil when debugging is off (the SDK adds no automatic debug file).
func (b *Bridge) cliDebugOptions(tag string) (debugFile string, onStderr func(chunk string)) {
	if !b.deps.Debug {
		return "", nil
	}

	seq := b.nextCLIDebugSeq.Add(1)
	ts := strings.NewReplacer(":", "-", ".", "-").Replace(b.deps.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
	dir := config.CLIDebugLogDir(b.deps.AgentDir)
	_ = os.MkdirAll(dir, logDirMode) // the write below reports the failure
	debugFile = filepath.Join(dir, ts+"-"+tag+"-"+strconv.FormatInt(seq, 10)+".log")
	b.debugf("cli-debug: %s #%d → %s", tag, seq, debugFile)

	return debugFile, func(chunk string) {
		defer b.recoverHandler("cli-stderr")

		for line := range strings.SplitSeq(strings.ReplaceAll(chunk, "\r\n", "\n"), "\n") {
			if line != "" {
				b.debugf("[cli-stderr %s#%d] %s", tag, seq, line)
			}
		}
	}
}

// diagDump writes an unconditional diagnostic entry for "should never happen" paths.
func (b *Bridge) diagDump(label string, data map[string]any) {
	entry := map[string]any{"ts": b.deps.Now().UTC().Format(time.RFC3339Nano), "label": label}
	maps.Copy(entry, data)

	line, err := json.Marshal(entry)
	if err != nil {
		return
	}

	path := config.DiagLogPath(b.deps.AgentDir)
	_ = appendLog(path, append(line, '\n')) // the debug log is best effort

	b.debugf("DIAG: %s (see %s)", label, path)
}

// Modes of the debug and diagnostic logs: they hold prompts and paths, so only the user reads them.
const (
	logDirMode  os.FileMode = 0o700
	logFileMode os.FileMode = 0o600
)
