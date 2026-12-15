// Package trace is the opt-in cache trace, a Go counterpart of pi-claude-bridge's src/cache-trace.ts in its "shape"
// mode: it records what each provider call sent (message digests and sizes, never content), the session sync decision,
// and the usage Claude Code reported, so a prompt-cache miss can be traced to the message that changed. Disabled unless
// CLAUDE_BRIDGE_TRACE_DIR is set; then every call returns at its first line.
//
//	CLAUDE_BRIDGE_TRACE_DIR=<dir>   record to <dir>/run-<time>-<pid>/{manifest.json,events.jsonl}
//
// The raw mode, the capture proxy and the session
// snapshots of the TypeScript recorder are not ported: they copy conversation content.
package trace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// EnvDir enables the trace.
const EnvDir = "CLAUDE_BRIDGE_TRACE_DIR"

type recorder struct {
	mu     sync.Mutex
	dir    string
	file   *os.File
	seq    int
	failed error
}

var (
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	once sync.Once
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	rec *recorder
)

// Enabled reports whether a trace is being recorded.
func Enabled() bool { return os.Getenv(EnvDir) != "" }

func get() *recorder {
	if !Enabled() {
		return nil
	}

	once.Do(func() {
		root := os.Getenv(EnvDir)
		dir := filepath.Join(
			root,
			fmt.Sprintf(
				"run-%s-%d",
				strings.NewReplacer(":", "-", ".", "-").Replace(time.Now().UTC().Format(time.RFC3339Nano)),
				os.Getpid(),
			),
		)
		r := &recorder{dir: dir}

		//nolint:gosec // G703: the path comes from the agent directory, not from untrusted input
		err := os.MkdirAll(dir, 0o700)
		if err != nil {
			r.failed = err
		} else {
			//nolint:errchkjson // plain values, so encoding cannot fail
			manifest, _ := json.MarshalIndent(map[string]any{
				"schema":    1,
				"startedAt": time.Now().UTC().Format(time.RFC3339),
				"pid":       os.Getpid(),
				"platform":  runtime.GOOS + "-" + runtime.GOARCH,
				"recording": "shape",
			}, "", " ")

			//nolint:gosec // G703: the path comes from the agent directory, not from untrusted input
			err := os.WriteFile(filepath.Join(dir, "manifest.json"), manifest, 0o600)
			if err != nil {
				r.failed = err
			}

			if r.failed == nil {
				//nolint:gosec // G304: the path comes from the agent directory
				r.file, r.failed = os.OpenFile(
					filepath.Join(dir, "events.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600,
				)
			}
		}

		if r.failed != nil {
			_, _ = fmt.Fprintf(os.Stderr, "claude-bridge: cache trace disabled: %v\n", r.failed)
		}

		rec = r
	})

	if rec.failed != nil {
		return nil
	}

	return rec
}

// Event appends one record. Recorder failures stop the trace and are reported once; they never reach a query.
func Event(kind string, fields map[string]any) {
	r := get()
	if r == nil {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.seq++

	record := map[string]any{"seq": r.seq, "t": time.Now().UTC().Format(time.RFC3339Nano), "type": kind}
	maps.Copy(record, fields)

	line, err := json.Marshal(record)
	if err == nil {
		_, err = r.file.Write(append(line, '\n'))
	}

	if err != nil {
		r.failed = err
		_, _ = fmt.Fprintf(os.Stderr, "claude-bridge: cache trace stopped: %v (%s)\n", err, r.dir)
	}
}

// Digest is a short content hash.
func Digest(v any) string {
	//nolint:errchkjson // plain values, so encoding cannot fail
	data, _ := json.Marshal(v)
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:8])
}

// Messages projects pi messages to role, digest and size.
func Messages(messages []map[string]any) []map[string]any {
	out := make([]map[string]any, len(messages))
	for i, m := range messages {
		//nolint:errchkjson // plain values, so encoding cannot fail
		data, _ := json.Marshal(m)
		role, _ := m["role"].(string)
		out[i] = map[string]any{"role": role, "digest": Digest(m), "bytes": len(data)}
	}

	return out
}
