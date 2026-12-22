package pigprune

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-prune/internal/engine"
	"github.com/8-six/truffle/extensions/pig-prune/internal/recall"
)

var errRecallArgs = errors.New("give either query or id")

// recallTool is recall: search, or read, what compactions took out of the context.
func recallTool(p *engine.State) sdk.ToolDefinition {
	return sdk.ToolDefinition{
		Name:  recall.Tool,
		Label: "Recall",
		Description: "Look up what was said or done before the last compaction of this session: the messages, tool " +
			"calls and results that the summary replaced. Give query (words that all must appear) to list matches, " +
			"then id to read one in full. It reads the record only and changes nothing. What it returns is as old as " +
			"the conversation was then, so read a file again rather than trust its earlier content.",
		PromptSnippet: "Search what a compaction removed from the context (recall)",
		PromptGuidelines: []string{
			"After a compaction, use recall before guessing or redoing: for something the user decided or forbade, " +
				"an exact value, an error or command output, or an approach already tried.",
		},
		DefaultActive: sdk.Bool(p.RecallEnabled()),
		Parameters: sdk.Schema{
			typeKey: "object",
			"properties": map[string]any{
				"query": map[string]any{typeKey: typeString, descriptionKey: "Words to search for; all must appear."},
				"id":    map[string]any{typeKey: typeString, descriptionKey: "The id of a match, to read it in full."},
				"offset": map[string]any{
					typeKey: "integer", "minimum": 0, descriptionKey: "With id: the character to continue from.",
				},
			},
			"additionalProperties": false,
		},
		Execute: func(ctx sdk.Context, params map[string]any) (any, error) {
			return runRecall(recall.Compacted(branchRaws(ctx)), params)
		},
	}
}

// recallNote marks the compaction summaries of a request while the session offers recall.
func recallNote(ctx sdk.Context, messages []any) ([]any, bool) {
	annotated, ok := recall.Annotate(messages)
	if !ok {
		return nil, false
	}

	active, err := ctx.GetActiveTools()
	if err != nil || !slices.Contains(active, recall.Tool) {
		return nil, false
	}

	return annotated, true
}

// runRecall answers one call from the history.
func runRecall(history recall.History, params map[string]any) (string, error) {
	query, _ := params["query"].(string)
	id, _ := params["id"].(string)

	if (query == "") == (id == "") {
		return "", errRecallArgs
	}

	if history.Empty() {
		return "Nothing has been compacted away yet: it is all still in your context.", nil
	}

	if query != "" {
		return history.Search(query), nil
	}

	offset, _ := params["offset"].(float64)

	text, err := history.Read(id, int(offset))
	if err != nil {
		return "", fmt.Errorf("recall: %w", err)
	}

	return text, nil
}
