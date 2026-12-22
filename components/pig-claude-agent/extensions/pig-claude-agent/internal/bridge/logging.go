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

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/promptcapture"
)

// Runes of a rate-limit event, a tool result and a steer shown in a log line.
const (
	rateLimitLogRunes  = 300
	toolResultLogRunes = 200
	steerLogRunes      = 60
)

// jsonForLog renders v as JSON for a log line; an unencodable value logs its encoding error.
func jsonForLog(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return err.Error()
	}

	return string(data)
}

func truncateRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}

	return s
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

// Modes of the debug and diagnostic logs: they hold prompts and paths, so only the user reads them.
const (
	logDirMode  os.FileMode = 0o700
	logFileMode os.FileMode = 0o600
)

// debugf appends a timestamped line to the debug log when Deps.Debug is set.
func (b *Bridge) debugf(format string, args ...any) {
	if !b.deps.Debug {
		return
	}

	line := fmt.Sprintf("[%s] %s\n", b.deps.Now().UTC().Format("2006-01-02T15:04:05.000Z"), fmt.Sprintf(format, args...))
	_ = appendLog(config.DebugLogPath(b.deps.AgentDir), []byte(line)) // the debug log is best effort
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

// reportLeaks names whatever a settled session left behind in one greppable line.
func (b *Bridge) reportLeaks(label string) {
	contexts := b.liveContexts()
	pendingCalls, liveStreams := 0, 0

	for _, c := range contexts {
		c.mu.Lock()

		pendingCalls += len(c.pendingToolCalls)
		if c.promptStream != nil {
			liveStreams++
		}
		c.mu.Unlock()
	}

	if len(contexts) == 0 && pendingCalls == 0 && liveStreams == 0 {
		return
	}

	b.debugf(
		"WARNING: %s left state behind — contexts=%d pendingToolCalls=%d promptStreams=%d",
		label,
		len(contexts),
		pendingCalls,
		liveStreams,
	)
}

// debugCaptureMiss logs why a system prompt matched no capture.
func (b *Bridge) debugCaptureMiss(d promptcapture.Diagnostic) {
	if len(d.Matches) == 0 {
		b.debugf(
			"prompt-capture: no match for %d-char system prompt. no known captures to compare against. known keys=0",
			len(d.SystemPrompt),
		)

		return
	}

	first := d.Matches[0]
	at := first.FirstDivergent
	from, to := max(at-missContextBefore, 0), min(at+missContextAfter, len(d.SystemPrompt))
	b.debugf(
		"prompt-capture: no match for %d-char system prompt. "+
			"closest known (%d-char) shares its first %d chars and diverges at offset %d: %q known keys=%d",
		len(d.SystemPrompt), len(first.Key), at, at, d.SystemPrompt[from:to], len(d.Matches),
	)
}

// debugSessionPaths logs where a session file was just written, to catch pi and Claude Code disagreeing about the
// project directory (symlinks, CLAUDE_CONFIG_DIR).
func (b *Bridge) debugSessionPaths(label, cwd, jsonlPath string) {
	if !b.deps.Debug {
		return
	}

	realCwd := safeRealpath(cwd)
	size := ""

	exists := false

	st, err := os.Stat(jsonlPath)
	if err == nil {
		exists, size = true, fmt.Sprintf(" size=%d", st.Size())
	}

	b.debugf("%s: cwd=%s", label, cwd)

	if realCwd != cwd {
		b.debugf("%s: realpath(cwd)=%s (DIFFERS — symlink-resolved path is what CC uses)", label, realCwd)
	}

	b.debugf("%s: jsonlPath=%s", label, jsonlPath)
	b.debugf("%s: fileExists=%t%s", label, exists, size)
	b.debugf(
		"%s: env.CLAUDE_CONFIG_DIR=%s HOME=%s", label, envOr("CLAUDE_CONFIG_DIR", "(unset)"), envOr("HOME", "(unset)"),
	)
}
