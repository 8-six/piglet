package crushtodo

import "github.com/MichaelKinsy/PiG/extensions/sdk"

// Schema words used more than once.
const (
	typeString    = "string"
	keyType       = "type"
	keyDesc       = "description"
	guidelineList = "`todo`"
)

// tool is todo. Its arguments follow the shape models are trained on: {"todos": [{content, status, activeForm}]}, the
// whole list each call.
func tool(a *app) sdk.ToolDefinition {
	entry := map[string]any{
		keyType:    "object",
		"required": []any{"content", "status", "activeForm"},
		"properties": map[string]any{
			"content": map[string]any{
				keyType: typeString, "minLength": 1, keyDesc: `The item, imperative: "Run the tests"`,
			},
			"status": map[string]any{keyType: typeString, "enum": []any{pending, inProgress, completed}},
			"activeForm": map[string]any{
				keyType: typeString, "minLength": 1,
				keyDesc: `Present continuous, shown while in progress: "Running the tests"`,
			},
		},
	}

	return sdk.ToolDefinition{
		Name:  toolName,
		Label: "To-Do",
		Description: "Write the session's to-do list: pass the whole list each time, in order. Use it to plan and " +
			"track work with three or more steps, or a list of tasks the user gave. The user sees the list above " +
			"the prompt and in the sidebar.",
		PromptSnippet: "Write the to-do list that tracks multi-step work",
		PromptGuidelines: []string{
			"Use " + guidelineList + " for work with 3+ steps or when the user gives a list of tasks; skip it for single " +
				"trivial tasks and conversation.",
			guidelineList + " replaces the whole list: send every item each time, completed ones included, in their order.",
			"In " + guidelineList + ", mark an item in_progress before starting it and completed as soon as it is done; " +
				"keep exactly one in_progress.",
			"In " + guidelineList + ", never mark an item completed while tests fail or the work is partial; add an " +
				"item for the blocker instead.",
			guidelineList + " items: content is imperative (\"Run the tests\"), activeForm is present continuous " +
				"(\"Running the tests\") and shows while the item is in progress.",
		},
		Parameters: sdk.Schema{
			keyType:    "object",
			"required": []any{"todos"},
			"properties": map[string]any{
				"todos": map[string]any{keyType: "array", "items": entry, keyDesc: "The whole updated list"},
			},
		},
		ExecutionMode: "sequential",
		Execute: func(ctx sdk.Context, params map[string]any) (any, error) {
			l, err := parse(params)
			if err != nil {
				//nolint:nilerr // the model reads the problem in the result
				return sdk.ToolResult{Content: toolName + ": " + err.Error(), IsError: true}, nil
			}

			a.set(l)
			a.show(ctx)

			return sdk.ToolResult{Content: l.summary(), Details: l}, nil
		},
	}
}
