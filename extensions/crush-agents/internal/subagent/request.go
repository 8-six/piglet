package subagent

import (
	"github.com/8-six/pig-crush/extensions/crush-shared/value"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
)

// Request is a parsed agent tool call.
type Request struct {
	ParentPolicy permission.Policy
	Prompt       string
	// Description is a few words for lists.
	Description string
	// Mode is the subagent mode, from subagent_type.
	Mode string
	// Model overrides the mode's model.
	Model string
	// Thinking overrides the mode's thinking level.
	Thinking string

	// Background and Worktree are nil when the call does not say. Background runs it without waiting for its report.
	Background *bool
	// Worktree runs it in its own worktree.
	Worktree *bool

	// Resume is the ID of a finished run to continue with Prompt.
	Resume string
}

// ParseRequest reads the tool parameters.
func ParseRequest(params map[string]any) Request {
	return Request{
		Prompt:      value.As[string](params["prompt"]),
		Description: value.As[string](params["description"]),
		Mode:        value.As[string](params["subagent_type"]),
		Model:       value.As[string](params["model"]),
		Thinking:    value.As[string](params["thinking"]),
		Background:  boolPtr(params, "run_in_background"),
		Worktree:    boolPtr(params, "worktree"),
		Resume:      value.As[string](params["resume"]),
	}
}

// boolPtr is params[key] when it is a bool, else nil.
func boolPtr(params map[string]any, key string) *bool {
	if b, ok := params[key].(bool); ok {
		return &b
	}

	return nil
}
