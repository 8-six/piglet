package crushwebtools

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-web-tools/internal/fetch"
	"github.com/8-six/pig-crush/extensions/crush-web-tools/internal/search"
)

// Schema keys.
const (
	keyType        = "type"
	keyDescription = "description"
)

// claudeProvider is crush-claude-agent's provider; on its models Claude Code may run the calls itself.
const claudeProvider = "claude-bridge"

// Nothing is required: PiG validates before Execute, and a call Claude Code already ran must reach Execute to be
// answered. Execute checks the arguments itself.
//
// The schemas are the union of rpiv-web-tools' and Claude Code's WebSearch and WebFetch inputs, so a call reads the
// same whichever side runs it.
func searchTool(a *answers) sdk.ToolDefinition {
	return sdk.ToolDefinition{
		Name:  SearchTool,
		Label: "Web Search",
		Description: "Search the web for current information. Returns titled results with URLs and snippets. " +
			"Use when you need information that is not in your training data.",
		Parameters: sdk.Schema{keyType: "object", "properties": map[string]any{
			"query": map[string]any{keyType: typeString, keyDescription: "The search query, specific and in natural language."},
			"max_results": map[string]any{
				keyType: "number", "minimum": 1, "maximum": maxResults, keyDescription: "How many results to return.",
			},
			"allowed_domains": stringList("Only include results from these domains."),
			"blocked_domains": stringList("Never include results from these domains."),
		}},
		Execute: func(ctx sdk.Context, args map[string]any) (any, error) {
			if res, ok := byProvider(ctx, a); ok {
				return res, nil
			}

			cfg := loadConfig(configPath())
			if !cfg.Enabled {
				return off(SearchTool), nil
			}

			query := strings.TrimSpace(value.As[string](args["query"]))
			if query == "" {
				return failed(SearchTool, errNoQuery), nil
			}

			q := search.Query{
				Text: query, Max: cfg.results(),
				Allowed: strs(args["allowed_domains"]), Blocked: strs(args["blocked_domains"]),
			}
			if n, ok := args["max_results"].(float64); ok && n > 0 {
				q.Max = clampResults(n)
			}

			results, err := search.Run(runContext(ctx), nil, backendOf(ctx, cfg), q)
			if err != nil {
				return failed(SearchTool, err), nil
			}

			return sdk.ToolResult{Content: searchText(q.Text, results)}, nil
		},
	}
}

func fetchTool(a *answers) sdk.ToolDefinition {
	return sdk.ToolDefinition{
		Name:  FetchTool,
		Label: "Web Fetch",
		Description: "Fetch an http or https URL. Returns the page as text (tags stripped), or raw text for plain " +
			"text and JSON, cut to 50 KB.",
		Parameters: sdk.Schema{keyType: "object", "properties": map[string]any{
			"url": map[string]any{keyType: typeString, keyDescription: "The URL to fetch. Must be http or https."},
			"prompt": map[string]any{
				keyType: typeString,
				keyDescription: "What to look for in the page. Only Claude Code uses it; elsewhere the whole page " +
					"comes back and you read it yourself.",
			},
			"raw": map[string]any{keyType: "boolean", keyDescription: "Return the HTML instead of its text."},
		}},
		Execute: func(ctx sdk.Context, args map[string]any) (any, error) {
			if res, ok := byProvider(ctx, a); ok {
				return res, nil
			}

			if !loadConfig(configPath()).Enabled {
				return off(FetchTool), nil
			}

			html, ok := args["raw"].(bool)

			target := strings.TrimSpace(value.As[string](args["url"]))

			page, err := fetch.Get(runContext(ctx), nil, target, fetch.Options{HTML: ok && html})
			if err != nil {
				return failed(FetchTool, err), nil
			}

			return sdk.ToolResult{Content: pageText(page)}, nil
		},
	}
}

// byProvider is the result of a call Claude Code ran itself, when the model is a claude-bridge one and
// crush-claude-agent claims the call.
func byProvider(ctx sdk.Context, a *answers) (sdk.ToolResult, bool) {
	if ctx.ModelProvider() != claudeProvider {
		return sdk.ToolResult{}, false
	}

	ans, ok := a.claimed(runContext(ctx), ctx.Events().Emit, ctx.ToolCallID())
	if !ok {
		return sdk.ToolResult{}, false
	}

	return sdk.ToolResult{Content: ans.Text, IsError: ans.IsError}, true
}

// clampResults is a requested result count in [1, maxResults]; a fraction such as 0.5 rounds up to one result.
func clampResults(n float64) int {
	return min(max(int(math.Ceil(n)), 1), maxResults)
}

// runContext is the call's cancellation context, so esc stops a request; outside a run Signal is nil, and Background
// stands in.
func runContext(ctx sdk.Context) context.Context {
	if c := ctx.Signal(); c != nil {
		return c
	}

	return context.Background()
}

// failed is the tool result of a call that went wrong: the model reads the reason, PiG sees no error.
func failed(tool string, err error) sdk.ToolResult {
	return sdk.ToolResult{Content: tool + ": " + err.Error(), IsError: true}
}

var errNoQuery = errors.New("query is required")

func off(tool string) sdk.ToolResult {
	return sdk.ToolResult{
		Content: tool + " is off: turn on Web search and fetch in the Web Tools page of /settings.", IsError: true,
	}
}

func searchText(query string, results []search.Result) string {
	if len(results) == 0 {
		return "No results for " + query + "."
	}

	var b strings.Builder

	for i, r := range results {
		fmt.Fprintf(&b, "%d. %s\n   %s\n", i+1, r.Title, r.URL)

		if r.Snippet != "" {
			fmt.Fprintf(&b, "   %s\n", r.Snippet)
		}
	}

	return strings.TrimSuffix(b.String(), "\n")
}

func pageText(p fetch.Page) string {
	var b strings.Builder

	fmt.Fprintf(&b, "URL: %s\n", p.URL)

	if p.Title != "" {
		fmt.Fprintf(&b, "Title: %s\n", p.Title)
	}

	fmt.Fprintf(&b, "\n%s", p.Text)

	if p.Truncated {
		fmt.Fprintf(&b, "\n\n[cut at %d KB]", fetch.MaxBytes>>10) //nolint:mnd // bytes to KB
	}

	return b.String()
}

func stringList(description string) map[string]any {
	return map[string]any{keyType: "array", "items": map[string]any{keyType: typeString}, keyDescription: description}
}

func strs(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}

	out := make([]string, 0, len(list))

	for _, it := range list {
		if s := strings.TrimSpace(value.As[string](it)); s != "" {
			out = append(out, s)
		}
	}

	return out
}
