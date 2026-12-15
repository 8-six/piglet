package subagent

import (
	"fmt"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
)

const (
	// ToolAgent starts and manages runs.
	ToolAgent = "agent"
	// ToolResult retrieves a run report.
	ToolResult = "crush_agent_status"
	// ToolSteer sends a message to a run.
	ToolSteer = "crush_agent_steer"
	// ToolStop stops a run.
	ToolStop = "crush_agent_stop"
)

// ToolNames are every tool this package registers; children past the depth limit do not get them.
//
//nolint:gochecknoglobals // callers use this shared public list
var ToolNames = []string{ToolAgent, ToolResult, ToolSteer, ToolStop}

// AgentDescription is the crush_agent tool's description, listing the subagent modes.
//
//nolint:revive // the flag reflects whether worktrees are enabled
func AgentDescription(modes []mode.Mode, worktrees bool) string {
	var b strings.Builder

	// Writes to a [strings.Builder] cannot fail.
	_, _ = b.WriteString("Start a subagent: a separate agent session that works on a task with its own context and " +
		"reports back. ")
	// Writes to a [strings.Builder] cannot fail.
	_, _ = b.WriteString("Use it for independent work that can run in parallel or would flood your context: " +
		"searches across many files, focused investigations, isolated changes. ")
	// Writes to a [strings.Builder] cannot fail.
	_, _ = b.WriteString("By default it runs in the background: you get its ID now and its report as a message " +
		"when it finishes; do not poll. ")
	// Writes to a [strings.Builder] cannot fail.
	_, _ = b.WriteString("Give a complete, self-contained prompt: the subagent sees nothing of this conversation. ")
	// Writes to a [strings.Builder] cannot fail.
	_, _ = b.WriteString("Finished subagents stay available: agent action=status returns a report again, " +
		"resume continues one with its context, and its transcript path works with read_session.")

	if worktrees {
		// Writes to a [strings.Builder] cannot fail.
		_, _ = b.WriteString(" Set worktree to true for changes that must not touch the user's checkout: " +
			"the subagent gets its own git worktree and branch holding a copy of the current working tree, " +
			"and nothing is merged back.")
	}

	_, _ = b.WriteString("\n\nSubagent modes (subagent_type):\n") // writes to a [strings.Builder] cannot fail

	for _, m := range modes {
		fmt.Fprintf(&b, "- %s: %s\n", m.Name, m.Description)
	}

	return b.String()
}

const (
	schemaMessage              = "message"
	schemaType                 = "type"
	schemaDescription          = "description"
	schemaObject               = "object"
	schemaProperties           = "properties"
	schemaRequired             = "required"
	schemaAdditionalProperties = "additionalProperties"
)

// AgentSchema is the crush_agent tool's parameters. The worktree parameter exists only when worktrees are enabled.
func AgentSchema(worktrees bool) map[string]any { //nolint:revive // the flag reflects whether worktrees are enabled
	props := map[string]any{
		"action": map[string]any{
			schemaType: "string", "enum": []any{"run", "status", "steer", "stop"},
			schemaDescription: "Action to perform; defaults to run.",
		},
		"id":                prop("string", "Run ID for status, steer or stop; omit for status to list runs."),
		"wait":              prop("boolean", "For status, wait for the run to finish."),
		schemaMessage:       prop("string", "Message to send when steering."),
		"prompt":            prop("string", "The complete task for the subagent."),
		schemaDescription:   prop("string", "A 3-6 word summary shown to the user."),
		"subagent_type":     prop("string", "Mode to use; general when omitted."),
		"model":             prop("string", "Model override, provider/id. Omit to use the mode's or this session's model."),
		"run_in_background": prop("boolean", "false waits for the result instead of returning at once."),
		"resume":            prop("string", "ID of a finished subagent to continue with this prompt, keeping its context."),
		"thinking": map[string]any{
			schemaType:        "string",
			"enum":            []any{"off", "minimal", "low", "medium", "high", "xhigh"},
			schemaDescription: "Thinking effort override. Omit to use the mode's or this session's level.",
		},
	}

	if worktrees {
		props["worktree"] = prop("boolean",
			"true runs the subagent in its own git worktree and branch (copy of the current working tree).")
	}

	return map[string]any{
		schemaType:                 schemaObject,
		schemaProperties:           props,
		schemaAdditionalProperties: false,
	}
}

// ResultSchema is crush_agent_status's parameters: no ID lists every run.
func ResultSchema() map[string]any {
	return map[string]any{
		schemaType: schemaObject,
		schemaProperties: map[string]any{
			"id":   prop("string", "Subagent ID. Omit to list every subagent of this session."),
			"wait": prop("boolean", "Wait for the subagent to finish."),
		},
		schemaAdditionalProperties: false,
	}
}

// SteerSchema is crush_agent_steer's parameters.
func SteerSchema() map[string]any {
	return map[string]any{
		schemaType: schemaObject,
		schemaProperties: map[string]any{
			"id":          prop("string", "Subagent ID returned by agent."),
			schemaMessage: prop("string", "What to tell the subagent."),
		},
		schemaRequired:             []any{"id", schemaMessage},
		schemaAdditionalProperties: false,
	}
}

// StopSchema is crush_agent_stop's parameters.
func StopSchema() map[string]any {
	return map[string]any{
		schemaType:                 schemaObject,
		schemaProperties:           map[string]any{"id": prop("string", "Subagent ID returned by agent.")},
		schemaRequired:             []any{"id"},
		schemaAdditionalProperties: false,
	}
}

func prop(kind, description string) map[string]any {
	return map[string]any{schemaType: kind, schemaDescription: description}
}
