package pigprune

import (
	"fmt"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-prune/internal/engine"
)

// compressTool is compress: replace earlier tool outputs with the model's summary.
func compressTool(p *engine.State) sdk.ToolDefinition {
	return sdk.ToolDefinition{
		Name:  engine.CompressTool,
		Label: "Compress",
		Description: "Replace the output of earlier tool calls you no longer need in full with your own summary, " +
			"to keep the context small. Name the tool call IDs and write a durable summary that keeps every fact " +
			"you still need: paths, line numbers, names, values, decisions, errors and follow-up steps. The summary " +
			"replaces the first call's output; the others point to it. Use it on large, finished explorations, not on " +
			"recent output, edits or writes; protected tools and unknown IDs are ignored with a reason. A warm-cache " +
			"compression is accepted only when the saved reads outweigh the cache rebuild; otherwise it is queued and " +
			"applied at the next free moment (cold cache, compaction or model change). Prefer large ranges at once " +
			"with compress over small pieces often.",
		PromptSnippet: "Replace finished tool outputs with your own durable summary (compress)",
		PromptGuidelines: []string{
			"Use compress only on large, finished tool outputs you no longer need; never include edit, write, " +
				"todo, ask, agent or compress outputs.",
			"Each compress summary must preserve every fact, path, line number, value and decision still needed " +
				"because the original outputs will no longer be shown in full.",
		},
		DefaultActive: sdk.Bool(p.CompressEnabled()),
		Parameters:    compressParameters(),
		Execute: func(ctx sdk.Context, params map[string]any) (any, error) {
			res, err := p.Compress(modelOf(ctx), params)
			if err != nil {
				return nil, fmt.Errorf("compress: %w", err)
			}

			if res.Entry != nil {
				err = ctx.AppendEntry(engine.EntryType, *res.Entry)
				if err != nil {
					return nil, fmt.Errorf("save the compression: %w", err)
				}
			}

			if res.Queue != nil {
				err = ctx.AppendEntry(engine.QueueType, *res.Queue)
				if err != nil {
					return nil, fmt.Errorf("save the compression queue: %w", err)
				}
			}

			publish(ctx, p)

			return compressMessage(res), nil
		},
	}
}

func compressParameters() sdk.Schema {
	return sdk.Schema{
		typeKey: "object",
		"properties": map[string]any{
			"tool_call_ids": map[string]any{
				typeKey: "array", "items": map[string]any{typeKey: typeString}, "minItems": 1, "uniqueItems": true,
				descriptionKey: "IDs of the finished tool calls whose output to replace, oldest first. Protected, " +
					"unknown, restored and already compressed IDs are ignored with an explanation.",
			},
			"summary": map[string]any{
				typeKey: typeString,
				descriptionKey: "Complete summary of every fact still needed from those outputs; it becomes the " +
					"only content kept for the first call and the others point to it. Include paths, line " +
					"numbers, names, values, decisions and pending steps.",
			},
		},
		"required":             []any{"tool_call_ids", "summary"},
		"additionalProperties": false,
	}
}

func compressMessage(res engine.CompressResult) string {
	var text string

	switch {
	case res.Applied > 0:
		text = fmt.Sprintf("Compressed the output of %d tool call(s). It takes effect from the next request.", res.Applied)
		if res.Warm {
			text += " The warm cache will be rebuilt."
		}
	case res.Queued > 0:
		text = fmt.Sprintf("Queued compression of %d tool call(s) until the next free cache moment "+
			"(cold cache, compaction or model change).", res.Queued)
	default:
		text = "Nothing was compressed."
	}

	if len(res.Ignored) > 0 {
		parts := make([]string, 0, len(res.Ignored))
		for _, item := range res.Ignored {
			parts = append(parts, item.ID+" ("+item.Reason+")")
		}

		text += "\nIgnored: " + strings.Join(parts, ", ")
	}

	return text
}
