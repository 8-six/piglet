package sidebar

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/8-six/pig-crush/frontend/contextdata"
	"github.com/8-six/pig-crush/frontend/models"
)

// Live is what the sidebar needs beyond PiG's footer. The `crush` extension writes it as one JSON file per session;
// every field may be missing, and a missing or broken file reads as the zero value.
type Live struct {
	// UpdatedAt is when it was written, Unix nanoseconds.
	UpdatedAt int64 `json:"updatedAt"`
	// Usage is the plan usage last published on pig-claude-bridge:usage; nil when none was.
	Usage  *Usage  `json:"usage,omitempty"`
	MCPs   []MCP   `json:"mcps,omitempty"`
	LSPs   []LSP   `json:"lsps,omitempty"`
	Skills []Skill `json:"skills,omitempty"`
	// Tasks is the to-do list of crush-todo's list, relayed by the crush extension.
	Tasks []Task `json:"todos,omitempty"`
	// Git is the working tree's state; nil outside a repository.
	Git *Git `json:"git,omitempty"`
	// Stats is the session's output speed and cache figures; nil until a message finished.
	Stats *Stats `json:"stats,omitempty"`
	// Models are the models PiG offers and the current model and thinking level; nil until the extension wrote them.
	Models *models.List `json:"models,omitempty"`
	// Context is the context window split by category, for the Context overlay; nil until the extension wrote it.
	Context *contextdata.Data `json:"context,omitempty"`
}

// Skill is one skill of the session; Path is its SKILL.md, empty when unknown.
type Skill struct {
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
}

// UnmarshalJSON reads a skill as an object, or as a plain name as older live files wrote it.
func (s *Skill) UnmarshalJSON(data []byte) error {
	var name string
	if json.Unmarshal(data, &name) == nil {
		*s = Skill{Name: name}

		return nil
	}

	type plain Skill

	var skill plain

	err := json.Unmarshal(data, &skill)
	if err != nil {
		return fmt.Errorf("decode skill: %w", err)
	}

	*s = Skill(skill)

	return nil
}

// Git is the repository state shown next to the branch. State is the operation in progress (merge, rebase,
// cherry-pick, revert, bisect) or empty.
type Git struct {
	State     string `json:"state,omitempty"`
	Behind    int    `json:"behind,omitempty"`
	Ahead     int    `json:"ahead,omitempty"`
	Stashes   int    `json:"stashes,omitempty"`
	Conflicts int    `json:"conflicts,omitempty"`
	Staged    int    `json:"staged,omitempty"`
	Unstaged  int    `json:"unstaged,omitempty"`
	Untracked int    `json:"untracked,omitempty"`
}

// Task is one entry of the to-do list; Status is pending, in_progress or completed.
type Task struct {
	Content    string `json:"content"`
	Status     string `json:"status"`
	ActiveForm string `json:"activeForm,omitempty"`
}

// Usage is a provider's plan limits, in the shape pig-claude-bridge:usage publishes.
type Usage struct {
	Provider string `json:"provider"`
	Plan     string `json:"plan,omitempty"`
	// UpdatedAt is when the limits were read, Unix seconds.
	UpdatedAt int64   `json:"updatedAt"`
	Limits    []Limit `json:"limits"`
}

// Limit is one plan limit.
type Limit struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Group string `json:"group"`
	// Utilization is 0 to 100.
	Utilization float64 `json:"utilization"`
	// ResetsAt is Unix seconds; 0 when unknown.
	ResetsAt int64 `json:"resetsAt,omitempty"`
}

// MCP is one MCP server and how many tools it gives the session.
type MCP struct {
	Name  string `json:"name"`
	Tools int    `json:"tools"`
}

// LSP is one language server; State is starting, ready, error or idle.
type LSP struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
	Errors   int    `json:"errors"`
	Warnings int    `json:"warnings"`
}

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
		_ = json.Unmarshal(data, &live)
	}

	*r = Reader{path: path, modTime: info.ModTime(), size: info.Size(), live: live, loaded: true}

	return live, true
}
