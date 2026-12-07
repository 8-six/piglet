package crushcacheawareprune

import (
	"fmt"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

const typeKey = "type"

// compressTool is crush_compress: replace earlier tool outputs with the model's summary. It is active by default only
// when the compress.enabled setting is on at the start of the session.
func compressTool(p *engine.State) sdk.ToolDefinition {
	return sdk.ToolDefinition{
		Name:  engine.CompressTool,
		Label: "Compress",
		Description: "Replace the output of earlier tool calls you no longer need in full with your own summary, " +
			"to keep the context small. Name the tool call IDs and write a summary that keeps every fact you still " +
			"need: paths, line numbers, names, values, decisions. The summary replaces the first call's output; the " +
			"others point to it. Use it on large, finished explorations, not on recent output or on edits. It rebuilds " +
			"the prompt cache from the first call on, so compress large ranges at once rather than small pieces often.",
		DefaultActive: sdk.Bool(p.CompressEnabled()),
		Parameters: sdk.Schema{
			typeKey: "object",
			"properties": map[string]any{
				"tool_call_ids": map[string]any{
					typeKey: "array", "items": map[string]any{typeKey: "string"}, "minItems": 1,
					"description": "IDs of the tool calls whose output to replace, oldest first.",
				},
				"summary": map[string]any{typeKey: "string", "description": "What you still need from those outputs."},
			},
			"required":             []any{"tool_call_ids", "summary"},
			"additionalProperties": false,
		},
		Execute: func(ctx sdk.Context, params map[string]any) (any, error) {
			en, count, err := p.Compress(params)
			if err != nil {
				return nil, fmt.Errorf("compress: %w", err)
			}

			err = ctx.AppendEntry(engine.EntryType, en)
			if err != nil {
				return nil, fmt.Errorf("save the compression: %w", err)
			}

			publish(ctx, p)

			return fmt.Sprintf("Compressed the output of %d tool call(s). It takes effect from the next request.", count), nil
		},
	}
}
