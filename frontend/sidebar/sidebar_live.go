package sidebar

import (
	"encoding/json"
	"fmt"

	"github.com/8-six/pig-crush/frontend/agents"
	"github.com/8-six/pig-crush/frontend/checkpoints"
	"github.com/8-six/pig-crush/frontend/ctxwindow"
	"github.com/8-six/pig-crush/frontend/modelpicker"
	"github.com/8-six/pig-crush/frontend/prune"
	"github.com/8-six/pig-crush/frontend/quota"
	"github.com/8-six/pig-crush/frontend/report"
	"github.com/8-six/pig-crush/frontend/settings"
)

// Live is what the sidebar needs beyond PiG's footer. The `crush` extension writes it as one JSON file per session;
// every field may be missing, and a missing or broken file reads as the zero value.
type Live struct {
	// UpdatedAt is when it was written, Unix nanoseconds.
	UpdatedAt int64 `json:"updatedAt"`
	// Quota is the current provider's quota as published on pig-crush:quota; nil when there is none.
	Quota  *quota.Data `json:"quota,omitempty"`
	MCPs   []MCP       `json:"mcps,omitempty"`
	LSPs   []LSP       `json:"lsps,omitempty"`
	Skills []Skill     `json:"skills,omitempty"`
	// Tasks is the to-do list of the crush extension's todo tool.
	Tasks []Task `json:"todos,omitempty"`
	// Git is the working tree's state; nil outside a repository.
	Git *Git `json:"git,omitempty"`
	// Stats is the session's output speed and cache figures; nil until a message finished.
	Stats *Stats `json:"stats,omitempty"`
	// Streaming is the message being streamed; nil between messages.
	Streaming *Streaming `json:"streaming,omitempty"`
	// Models are the models PiG offers and the current model and thinking level; nil until the extension wrote them.
	Models *modelpicker.List `json:"models,omitempty"`
	// Context is the context window split by category, for the Context overlay; nil until the extension wrote it.
	Context *ctxwindow.Data `json:"context,omitempty"`
	// Tools is the /tools screen's data; nil until the extension wrote it.
	Tools []report.Tool `json:"tools,omitempty"`
	// Cost is the /cost screen's data; nil until the extension wrote it.
	Cost *report.Cost `json:"cost,omitempty"`
	// SystemPrompt is the /prompts screen's text.
	SystemPrompt string `json:"systemPrompt,omitempty"`
	// Prune is the crush-cache-aware-prune report; nil until that extension published one.
	Prune *prune.Data `json:"prune,omitempty"`
	// Checkpoints is the crush-checkpoints report; nil until that extension published one.
	Checkpoints *checkpoints.Data `json:"checkpoints,omitempty"`
	// Agents is the crush-agents report; nil until that extension published one.
	Agents *agents.Data `json:"agents,omitempty"`
	// Commands are the slash commands extensions registered; nil until the crush extension wrote them.
	Commands []string `json:"commands,omitempty"`
	// SettingsTabs are the pages extensions add to /settings after the Crush tab.
	SettingsTabs []settings.Page `json:"settingsTabs,omitempty"`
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

// Git is the repository state shown next to the branch. State is the operation in progress (merge, rebase, cherry-pick,
// revert, bisect) or empty.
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
