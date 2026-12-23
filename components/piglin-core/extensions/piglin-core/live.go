package piglincore

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/atomicfile"

	"github.com/8-six/piglin/extensions/piglin-core/internal/git"
	"github.com/8-six/piglin/extensions/piglin-core/internal/stats"
)

// liveFile is what the frontend reads; add fields there first. UpdatedAt is Unix nanoseconds, set by writeLive.
type liveFile struct {
	UpdatedAt int64           `json:"updatedAt"`
	Quota     json.RawMessage `json:"quota,omitempty"`
	// Streaming is the message being streamed, written between updates by messageUpdated.
	Streaming *stats.StreamingFile `json:"streaming,omitempty"`
	Todos     []todoItem           `json:"todos,omitempty"`
	Git       *git.Status          `json:"git,omitempty"`
	Models    *modelFile           `json:"models,omitempty"`
	// Context is the window's split by category for the Context overlay.
	Context *contextFile `json:"context,omitempty"`
	// Tools is the /tools screen: every tool by source with its declaration size and calls.
	Tools []toolEntry `json:"tools,omitempty"`
	// Cost is the /cost screen: branch token totals and the model's prices.
	Cost *costFile `json:"cost,omitempty"`
	// SystemPrompt is the /prompts screen's text.
	SystemPrompt string `json:"systemPrompt,omitempty"`
	// Prune is pig-prune's report, relayed as it came (see its report type for the keys).
	Prune json.RawMessage `json:"prune,omitempty"`
	// SettingsTabs are the /settings pages other extensions announced, relayed as they came, sorted by order.
	SettingsTabs []json.RawMessage `json:"settingsTabs,omitempty"`
	// Agents is pig-durable's report, relayed as it came (see its report type for the keys).
	Agents json.RawMessage `json:"agents,omitempty"`
	// Jobs are pig-durable's background jobs, relayed as they came (see its JobInfo type for the keys).
	Jobs json.RawMessage `json:"jobs,omitempty"`
	// Commands are the registered slash commands; nil when PiG did not answer.
	Commands []string `json:"commands,omitempty"`
}

// todoItem is one entry of the to-do list; Status is pending, in_progress or completed.
type todoItem struct {
	Content    string `json:"content"`
	Status     string `json:"status"`
	ActiveForm string `json:"activeForm,omitempty"`
}

// toolEntry is a row of /tools.
type toolEntry struct {
	Name   string `json:"name"`
	Source string `json:"source,omitempty"`
	Active bool   `json:"active,omitempty"`
	Tokens int    `json:"tokens,omitempty"`
	Calls  int    `json:"calls,omitempty"`
}

// costFile is the /cost screen: the branch's token totals and the model's prices per million tokens.
type costFile struct {
	Input          int           `json:"input,omitempty"`
	Output         int           `json:"output,omitempty"`
	CacheRead      int           `json:"cacheRead,omitempty"`
	CacheWrite     int           `json:"cacheWrite,omitempty"`
	Messages       int           `json:"messages,omitempty"`
	InputRate      float64       `json:"inputRate,omitempty"`
	OutputRate     float64       `json:"outputRate,omitempty"`
	CacheReadRate  float64       `json:"cacheReadRate,omitempty"`
	CacheWriteRate float64       `json:"cacheWriteRate,omitempty"`
	Extra          []stats.Extra `json:"extra,omitempty"`
}

const (
	liveDirMode  = 0o750
	liveFileMode = 0o600

	stampBytes = 20 // the digits of a time in nanoseconds
)

// livePath is <agentDir>/piglin/live/<hash of session file>.json, as in livefile.Path.
func livePath(agentDir, sessionFile string) string {
	if agentDir == "" || sessionFile == "" {
		return ""
	}

	sum := sha256.Sum256([]byte(sessionFile))

	return filepath.Join(agentDir, "piglin", "live", hex.EncodeToString(sum[:8])+".json")
}

// writeLive stores body, an encoded [liveFile] without its time, at path with the time of now.
func writeLive(path string, body []byte) error {
	dir := filepath.Dir(path)

	err := os.MkdirAll(dir, liveDirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	stamped := fmt.Appendf(make([]byte, 0, len(body)+stampBytes), `{"updatedAt":%d%s`, time.Now().UnixNano(),
		bytes.TrimPrefix(body, []byte(`{"updatedAt":0`)))

	return atomicfile.Write(path, stamped, liveFileMode)
}
