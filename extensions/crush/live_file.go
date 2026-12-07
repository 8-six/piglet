package crush

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/8-six/pig-crush/extensions/crush/internal/git"
	"github.com/8-six/pig-crush/extensions/crush/internal/stats"
)

// liveFile is what the frontend's sidebar reads (frontend/sidebar.Live); a field is added there before it is added
// here. UpdatedAt is Unix nanoseconds.
type liveFile struct {
	UpdatedAt int64           `json:"updatedAt"`
	Quota     json.RawMessage `json:"quota,omitempty"`
	// Streaming is the message being streamed, written between updates by messageUpdated.
	Streaming *stats.StreamingFile `json:"streaming,omitempty"`
	MCPs      []mcpState           `json:"mcps,omitempty"`
	LSPs      []lspState           `json:"lsps,omitempty"`
	Skills    []skillRef           `json:"skills,omitempty"`
	Todos     []todoItem           `json:"todos,omitempty"`
	Git       *git.Status          `json:"git,omitempty"`
	Stats     *stats.File          `json:"stats,omitempty"`
	Models    *modelFile           `json:"models,omitempty"`
	// Context is the window's split by category for the Context overlay.
	Context *contextFile `json:"context,omitempty"`
	// Prune is crush-cache-aware-prune's report, relayed as it came (see its report type for the keys).
	Prune json.RawMessage `json:"prune,omitempty"`
	// SettingsTabs are the /settings pages other extensions announced, relayed as they came, sorted by order.
	SettingsTabs []json.RawMessage `json:"settingsTabs,omitempty"`
	// Checkpoints is the checkpoints package's report, relayed as it came (see its report type for the keys).
	Checkpoints json.RawMessage `json:"checkpoints,omitempty"`
	// Agents is crush-agents' report, relayed as it came (see its report type for the keys).
	Agents json.RawMessage `json:"agents,omitempty"`
	// Claude is crush-claude-agent's state, relayed as it came (see its schema for the keys).
	Claude json.RawMessage `json:"claude,omitempty"`
	// Commands are the names of the slash commands extensions registered, so ctrl+p can hide an entry whose extension
	// is not installed; nil when PiG did not answer.
	Commands []string `json:"commands,omitempty"`
}

// skillRef is a skill the frontend lists: its name and the SKILL.md it reads for the viewer.
type skillRef struct {
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
}

// todoItem is one entry of the to-do list; Status is pending, in_progress or completed.
type todoItem struct {
	Content    string `json:"content"`
	Status     string `json:"status"`
	ActiveForm string `json:"activeForm,omitempty"`
}

// mcpState is an MCP server and how many of its tools are active.
type mcpState struct {
	Name  string `json:"name"`
	Tools int    `json:"tools"`
}

// lspState is one language server as pig-lsp reports it; State is starting, ready, error or idle.
type lspState struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
	Errors   int    `json:"errors"`
	Warnings int    `json:"warnings"`
}

// liveDirMode is the mode of the live directory.
const liveDirMode = 0o750

// livePath is the live file of a session: <agentDir>/pig-crush/live/<hex of sha256(session file)[:8]>.json, the same
// path frontend/sidebar.Path reads. It is "" when either input is unknown.
func livePath(agentDir, sessionFile string) string {
	if agentDir == "" || sessionFile == "" {
		return ""
	}

	sum := sha256.Sum256([]byte(sessionFile))

	return filepath.Join(agentDir, "pig-crush", "live", hex.EncodeToString(sum[:8])+".json")
}

// writeLive stores live at path atomically, so the reader never sees half a file.
func writeLive(path string, live liveFile) error {
	data, err := json.Marshal(live)
	if err != nil {
		return fmt.Errorf("encode live state: %w", err)
	}

	dir := filepath.Dir(path)

	err = os.MkdirAll(dir, liveDirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".live-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}

	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("write %s: %w", tmp.Name(), err)
	}

	err = os.Rename(tmp.Name(), path)
	if err != nil {
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}
