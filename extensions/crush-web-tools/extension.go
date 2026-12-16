// Package crushwebtools is the crush-web-tools extension of pig-crush: web_search and web_fetch for every model, after
// pigpen's rpiv-web-tools.
package crushwebtools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
	"github.com/8-six/pig-crush/extensions/crush-shared/value"
	"github.com/8-six/pig-crush/extensions/crush-shared/webbus"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-web-tools/internal/fetch"
	"github.com/8-six/pig-crush/extensions/crush-web-tools/internal/search"
)

// answers routes the [Answer]s on the bus to the calls waiting for them.
type answers struct {
	mu      sync.Mutex // guards waiting and once
	waiting map[string]chan Answer
	once    sync.Once
}

// listen subscribes to [AnswerChannel] once.
func (a *answers) listen(ctx sdk.Context) {
	a.once.Do(func() {
		// Events are best effort; without the bus the panel stays empty.
		_, _ = ctx.Events().On(AnswerChannel, func(_ sdk.Context, data any) error {
			a.deliver(decodeAnswer(data))

			return nil
		})
	})
}

func (a *answers) deliver(ans Answer) {
	a.mu.Lock()
	ch := a.waiting[ans.ToolCallID]
	a.mu.Unlock()

	if ch == nil {
		return
	}

	select {
	case ch <- ans:
	default:
	}
}

// claimed asks whether the provider ran the call id itself and waits for its result.
func (a *answers) claimed(ctx context.Context, emit func(channel string, data any) error, id string) (Answer, bool) {
	ch := make(chan Answer, 2) //nolint:mnd // the claim and the result

	a.mu.Lock()
	if a.waiting == nil {
		a.waiting = map[string]chan Answer{}
	}

	a.waiting[id] = ch
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		delete(a.waiting, id)
		a.mu.Unlock()
	}()

	if emit(AskChannel, Ask{ToolCallID: id}) != nil {
		return Answer{}, false
	}

	timer := time.NewTimer(claimTimeout)
	defer timer.Stop()

	claimed := false

	for {
		select {
		case ans := <-ch:
			if !ans.Handled {
				return Answer{}, false
			}

			if !ans.Pending {
				return ans, true
			}

			claimed = true

			timer.Reset(resultTimeout)
		case <-timer.C:
			if claimed {
				return Answer{ToolCallID: id, Handled: true, Text: "web tool: no result from the provider", IsError: true}, true
			}

			return Answer{}, false
		case <-ctx.Done():
			return Answer{ToolCallID: id, Handled: true, Text: "web tool cancelled", IsError: true}, true
		}
	}
}

// How long a call waits for a provider to say whether it ran the call, and then for the result of a claimed call.
//
//nolint:gochecknoglobals // tests shorten them
var (
	claimTimeout  = 2 * time.Second
	resultTimeout = 2 * time.Minute
)

func decodeAnswer(data any) Answer {
	var ans Answer

	raw, err := json.Marshal(data)
	if err == nil {
		_ = json.Unmarshal(raw, &ans) // malformed input keeps the zero value
	}

	return ans
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	a := &answers{}
	e := sdk.New("crush-web-tools")

	e.RegisterTool(searchTool(a))
	e.RegisterTool(fetchTool(a))
	e.ToolRenderer(cards.Renderer(map[string]cards.Body{SearchTool: cards.Output, FetchTool: cards.Output}))

	e.OnEvent(sdk.EventSessionStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		a.listen(ctx)

		return nil, nil //nolint:nilnil // PiG handler
	})
	e.OnEvent(sdk.EventSessionStart, announcer())

	visible := visibility()
	e.OnEvent(sdk.EventSessionStart, visible)
	e.OnEvent(sdk.EventModelSelect, visible)
	e.OnEvent(sdk.EventBeforeAgentStart, visible)

	return e
}

// visibility keeps the tools active while they can run: the effective config for the model's provider is on. It
// restores only the tools it hid, so a tool the user turned off stays off.
func visibility() sdk.EventFunc {
	var (
		mu     sync.Mutex // guards hidden
		hidden []string
	)

	return func(ctx sdk.Context, data map[string]any) (any, error) {
		provider := ctx.ModelProvider()

		if model, ok := data["model"].(map[string]any); ok {
			if p, ok := model["provider"].(string); ok && p != "" {
				provider = p
			}
		}

		active, err := ctx.GetActiveTools()
		if err != nil {
			return nil, nil //nolint:nilerr // no session yet
		}

		res, cfgErr := resolvedFor(provider)
		on := cfgErr == nil && res.Enabled

		mu.Lock()

		next := hideTools(active, &hidden)
		if on {
			next = showTools(active, &hidden)
		}

		mu.Unlock()

		if !slices.Equal(next, active) {
			ctx.SetActiveTools(next)
		}

		return nil, nil
	}
}

// showTools is active with the web tools it hid put back.
func showTools(active []string, hidden *[]string) []string {
	next := slices.Clone(active)
	for _, name := range *hidden {
		if !slices.Contains(next, name) {
			next = append(next, name)
		}
	}

	*hidden = nil

	return next
}

// hideTools is active without the web tools; hidden tracks the ones it took out.
func hideTools(active []string, hidden *[]string) []string {
	names := []string{SearchTool, FetchTool}
	next := make([]string, 0, len(active))

	for _, name := range active {
		if slices.Contains(names, name) {
			if !slices.Contains(*hidden, name) {
				*hidden = append(*hidden, name)
			}

			continue
		}

		next = append(next, name)
	}

	return next
}

// Channels on the event bus. docs/ref/web-tools.md describes them; the web bus's own live in crush-shared/webbus.
const (
	// AskChannel carries an [Ask] from this extension to whoever ran the call itself, crush-provider-claude today.
	AskChannel = webbus.AskChannel
	// AnswerChannel carries the [Answer] to an [Ask].
	AnswerChannel = webbus.AnswerChannel
)

// Tool names, shared with crush-provider-claude, which shows Claude Code's own WebSearch and WebFetch under them.
const (
	SearchTool = "web_search"
	FetchTool  = "web_fetch"
)

// Ask is the web bus's question, [webbus.Ask].
type Ask = webbus.Ask

// Answer is the web bus's reply, [webbus.Answer].
type Answer = webbus.Answer

// Tab is the settings page's schema, [settingspage.Tab].
type Tab = settingspage.Tab

// TabGroup is a titled group of settings, [settingspage.Group].
type TabGroup = settingspage.Group

// TabField is one setting, [settingspage.Field].
type TabField = settingspage.Field

// announcer publishes the settings page at session start and whenever the crush extension asks for the pages again.
func announcer() sdk.EventFunc {
	var pages settingspage.Announcer

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		path := configPath()
		if path == "" {
			return nil, nil
		}

		page := settingsPage(path)

		pages.Announce(ctx, page)

		return nil, nil
	}
}

// Schema keys.
const (
	keyType        = "type"
	keyDescription = "description"
)

// claudeProvider is crush-provider-claude's provider; on its models Claude Code may run the calls itself.
const claudeProvider = "claude"

// Nothing is required: PiG validates before Execute, and a call Claude Code already ran must reach Execute to be
// answered.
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
			res, cfgErr := resolvedFor(ctx.ModelProvider())
			if cfgErr != nil {
				return failed(SearchTool, cfgErr), nil
			}

			if !res.Enabled {
				return off(SearchTool), nil
			}

			if result, ok := a.byProvider(ctx, res); ok {
				return result, nil
			}

			if !res.BackendAllowed {
				return off(SearchTool), nil
			}

			query := strings.TrimSpace(value.As[string](args["query"]))
			if query == "" {
				return failed(SearchTool, errNoQuery), nil
			}

			q := search.Query{
				Text: query, Max: res.MaxResults,
				Allowed: strs(args["allowed_domains"]), Blocked: strs(args["blocked_domains"]),
			}
			if n, ok := args["max_results"].(float64); ok && n > 0 {
				q.Max = clampResults(n)
			}

			results, err := search.Run(runContext(ctx), nil, backendOf(ctx, res), q)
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
			res, cfgErr := resolvedFor(ctx.ModelProvider())
			if cfgErr != nil {
				return failed(FetchTool, cfgErr), nil
			}

			if !res.Enabled {
				return off(FetchTool), nil
			}

			if result, ok := a.byProvider(ctx, res); ok {
				return result, nil
			}

			if !res.BackendAllowed {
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

// byProvider is the result of a call Claude Code ran itself, when the model is a claude-bridge one in auto mode and
// crush-provider-claude claims the call. An error from the provider falls back to the backend when it is allowed.
func (a *answers) byProvider(ctx sdk.Context, res resolved) (sdk.ToolResult, bool) {
	return a.native(runContext(ctx), res, ctx.ToolCallID(), ctx.Events().Emit)
}

// native is byProvider without the host context, so a test can drive the webbus directly.
func (a *answers) native(
	ctx context.Context, res resolved, id string, emit func(channel string, data any) error,
) (sdk.ToolResult, bool) {
	if res.Provider != claudeProvider || res.Mode != modeAuto {
		return sdk.ToolResult{}, false
	}

	ans, ok := a.claimed(ctx, emit, id)
	if !ok || (ans.IsError && res.BackendAllowed) {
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
