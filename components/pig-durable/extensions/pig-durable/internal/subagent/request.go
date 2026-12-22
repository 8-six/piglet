package subagent

import (
	"strings"

	"github.com/8-six/truffle/extensions/pig-kit/value"

	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
	"github.com/8-six/truffle/extensions/pig-durable/internal/permission"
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
		Prompt: value.As[string](params["prompt"]), Description: value.As[string](params["description"]),
		Mode: value.As[string](params["subagent_type"]), Model: value.As[string](params["model"]),
		Thinking: value.As[string](params["thinking"]), Background: boolPtr(params, "run_in_background"),
		Worktree: boolPtr(params, "worktree"), Resume: value.As[string](params["resume"]),
	}
}

// boolPtr is params[key] when it is a bool, else nil.
func boolPtr(params map[string]any, key string) *bool {
	if b, ok := params[key].(bool); ok {
		return &b
	}

	return nil
}

// names joins the modes' names with commas.
func names(modes []mode.Mode) string {
	out := make([]string, len(modes))

	for i, md := range modes {
		out[i] = md.Name
	}

	return strings.Join(out, ", ")
}

// pick is the call's value, else the mode's, else fallback.
func pick(call, fromMode *bool, fallback bool) bool {
	switch {
	case call != nil:
		return *call
	case fromMode != nil:
		return *fromMode
	default:
		return fallback
	}
}
