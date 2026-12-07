package crushask

import "github.com/MichaelKinsy/PiG/extensions/sdk"

// tool is ask. Its arguments keep the shape of Claude Code's AskUserQuestion, which models are trained on.
func tool() sdk.ToolDefinition {
	option := map[string]any{
		keyType: typeObject,
		keyReq:  []any{"label", keyDesc},
		keyProps: map[string]any{
			"label":   bounded("The choice, 1-5 words", maxLabel),
			keyDesc:   text("What choosing it means: trade-offs, consequences"),
			"preview": text("Optional text shown while the option is focused: a snippet, a mockup"),
		},
	}

	question := map[string]any{
		keyType: typeObject,
		keyReq:  []any{"question", "header", "options"},
		keyProps: map[string]any{
			"question": text("The full question, ending with a question mark"),
			"header":   bounded("A short tab label: \"Auth method\"", maxHeader),
			"options": map[string]any{
				keyType: "array", "items": option, "minItems": minOptions, "maxItems": maxOptions,
				keyDesc: "2-4 distinct choices; a free-text row is added automatically",
			},
			"multiSelect": map[string]any{keyType: "boolean", "default": false, keyDesc: "Allow several choices"},
		},
	}

	return sdk.ToolDefinition{
		Name:          "ask",
		Label:         "Question",
		Description:   description,
		PromptSnippet: "Ask the user multiple-choice questions",
		PromptGuidelines: []string{
			"Use `ask` only for decisions that are the user's to make; " +
				"settle what the code or sensible defaults answer yourself.",
		},
		Parameters: sdk.Schema{
			keyType: typeObject,
			keyReq:  []any{"questions"},
			keyProps: map[string]any{
				"questions": map[string]any{keyType: "array", "items": question, "minItems": 1, "maxItems": maxQuestions},
			},
		},
		ExecutionMode: "sequential",
		Execute:       execute,
	}
}

// execute shows the questions and returns the answers; without an interactive UI it says to ask in chat.
func execute(ctx sdk.Context, params map[string]any) (any, error) {
	questions, err := parse(params)
	if err != nil {
		//nolint:nilerr // the model reads the problem in the result
		return sdk.ToolResult{Content: "ask: " + err.Error(), IsError: true}, nil
	}

	// In RPC mode Custom returns at once without showing anything, so the user could never answer.
	if !ctx.HasUI() || ctx.Mode() == "rpc" {
		return sdk.ToolResult{
			Content: "ask needs PiG's interactive terminal UI, which this session does not have; ask the user " +
				"in chat, or decide with sensible defaults and say which you chose.",
			IsError: true,
		}, nil
	}

	screen := &screen{paint: painter(ctx), model: newModel(questions)}

	_, err = ctx.Custom(screen, sdk.RemoteOverlayOptions{
		Overlay: true,
		OverlayOptions: &sdk.OverlayOptions{
			Width: sdk.OverlayPercent(fullWidth), Anchor: "bottom-center",
			Margin: &sdk.OverlayMargin{Left: 1, Right: 1},
		},
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // PiG's own error
	}

	if !screen.model.done {
		return sdk.ToolResult{
			Content: "The user dismissed the questions without answering. Ask them in chat or continue with what you know.",
		}, nil
	}

	answers := screen.model.answers()

	return sdk.ToolResult{Content: result(answers), Details: map[string]any{"answers": answers}}, nil
}

const description = "Ask the user 1-4 multiple-choice questions when a decision is theirs to make: preferences, " +
	"ambiguous requirements, choices between approaches. Each question has 2-4 options; the user can also type " +
	"their own answer. Put a recommended option first and end its label with \"(Recommended)\"."

const fullWidth = 100

// Schema words used more than once.
const (
	typeObject = "object"
	typeString = "string"
	keyType    = "type"
	keyDesc    = "description"
	keyProps   = "properties"
	keyReq     = "required"
)

// text is a string property of the tool's schema.
func text(desc string) map[string]any {
	return map[string]any{keyType: typeString, keyDesc: desc}
}

// bounded is a string property with a longest length.
func bounded(desc string, longest int) map[string]any {
	return map[string]any{keyType: typeString, "maxLength": longest, keyDesc: desc}
}
