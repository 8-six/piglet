// Package crushcacheawareprune is the crush-cache-aware-prune extension of pig-crush: it replaces stale tool output
// with short placeholders when that costs no prompt-cache rebuild, caps the context of long-window models, offers the
// optional crush_compress tool, owns the "Pruning" settings page and publishes its figures for the live file.
package crushcacheawareprune

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

const tokenDim = "dim"

// cardResolver gives crush_compress a result renderer; every other tool keeps what the remaining resolvers choose.
func cardResolver(name string, next func() *sdk.ToolRenderers) *sdk.ToolRenderers {
	if name != engine.CompressTool {
		return next()
	}

	return &sdk.ToolRenderers{
		Shell: sdk.ToolRenderShellSelf,
		Result: func(
			ctx sdk.Context, result sdk.ToolRenderResult, opts sdk.ToolRenderResultOptions,
			render sdk.ToolRenderContext, _ int,
		) ([]string, error) {
			if opts.IsPartial {
				return nil, nil
			}

			text := resultText(result)
			if render.IsError {
				return errorRows(text), nil
			}

			summary, _ := render.Args["summary"].(string)

			return cardBody(painter(ctx), summary, text), nil
		},
	}
}

// cardBody is the summary the model kept in place of the outputs, then the result in dim; without a summary, the
// result.
func cardBody(paint func(token, text string) string, summary, result string) []string {
	summary, result = strings.TrimSpace(summary), strings.TrimSpace(result)
	if summary == "" {
		if result == "" {
			return []string{paint(tokenDim, "No output")}
		}

		return strings.Split(result, "\n")
	}

	rows := strings.Split(summary, "\n")
	if result != "" {
		rows = append(rows, paint(tokenDim, result))
	}

	return rows
}

// errorRows is an error text, one row per line.
func errorRows(text string) []string {
	return strings.Split(strings.TrimRight(text, "\n"), "\n")
}

func resultText(result sdk.ToolRenderResult) string {
	var texts []string

	for _, block := range result.Content {
		if block["type"] == "text" {
			if text, ok := block["text"].(string); ok {
				texts = append(texts, text)
			}
		}
	}

	return strings.Join(texts, "\n")
}

// painter colours with the active theme; without a UI text stays plain.
func painter(ctx sdk.Context) func(token, text string) string {
	if !ctx.HasUI() {
		return func(_, text string) string { return text }
	}

	theme := ctx.UITheme()

	return func(token, text string) (out string) {
		defer func() {
			if recover() != nil { // an unknown token panics
				out = text
			}
		}()

		return theme.Fg(token, text)
	}
}

func pruneCompletions(prefix string) ([]sdk.AutocompleteItem, error) {
	options := engine.Completions(prefix)

	items := make([]sdk.AutocompleteItem, 0, len(options))
	for _, item := range options {
		items = append(items, sdk.AutocompleteItem{Value: item.Value, Description: item.Description})
	}

	return items, nil
}

// pruneDescription is /prune's help line.
const pruneDescription = "Context pruning: /prune now, /prune on, /prune off, /prune restore <call id>"

// pruneCommand is /prune now, on and off, which only set a flag and update the footer, and /prune restore <id>, which
// the restore overlay sends to bring one pruned result back for good. The figures are in the context overlay.
func pruneCommand(p *engine.State) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		err := runPrune(ctx, p, args)
		if err != nil {
			return err
		}

		showStatus(ctx, p)
		publish(ctx, p)

		return nil
	}
}

// restoreArg is the /prune subcommand the restore overlay sends.
const restoreArg = "restore"

func runPrune(ctx sdk.Context, p *engine.State, args string) error {
	sub, id, _ := strings.Cut(strings.TrimSpace(args), " ")
	if sub != restoreArg {
		return p.Command(args)
	}

	e, err := p.Unprune(strings.TrimSpace(id))
	if err != nil {
		return err
	}

	err = ctx.AppendEntry(engine.EntryType, e)
	if err != nil {
		return fmt.Errorf("save the restore of %s: %w", id, err)
	}

	return nil
}

// sessionStart rereads the settings for the session's directory, rebuilds the state from the session's entries,
// announces the settings page and publishes the report.
func sessionStart(p *engine.State) sdk.EventFunc {
	var once sync.Once

	announce := announcer(p)

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
		p.UseSettings(dir, ctx.Cwd())

		entries, err := ctx.GetEntries()
		if err != nil {
			entries = nil
		}

		p.Restore(entries)

		failure := p.SettingsFailure()
		if failure != nil && ctx.HasUI() {
			ctx.Notify(fmt.Sprintf("crush-cache-aware-prune: %v", failure), "warning")
		}

		announce(ctx)

		once.Do(func() {
			// Events are best effort; without the bus the panel stays empty.
			_, _ = ctx.Events().On(PruneRequest, func(ctx sdk.Context, _ any) error {
				p.Forget()
				publish(ctx, p)

				return nil
			})
		})

		publish(ctx, p)

		return noResult()
	}
}

// contextEvent rewrites the messages of each request: applied prunes always, new ones when the gate allows.
func contextEvent(p *engine.State) sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		messages, _ := data["messages"].([]any)

		req := engine.Request{
			Messages: messages, Model: modelOf(ctx), CurrentProvider: ctx.ModelProvider(), CurrentModel: ctx.Model(),
		}

		res := p.Rewrite(req)
		if res.Save != nil {
			err := ctx.AppendEntry(engine.EntryType, *res.Save)
			if err != nil {
				debugf("save prunes: %v", err)
			}
		}

		showStatus(ctx, p)
		publish(ctx, p)

		if res.Messages == nil {
			return noResult()
		}

		return map[string]any{"messages": res.Messages}, nil
	}
}

// modelOf is the active model with its cache prices from PiG's registry.
func modelOf(ctx sdk.Context) engine.Model {
	m := engine.Model{Provider: ctx.ModelProvider(), ID: ctx.Model()}

	info, err := ctx.GetModelInfo()
	if err == nil && info != nil {
		m.Input, m.CacheRead, m.CacheWrite = info.InputCostPer1M, info.CacheReadCostPer1M, info.CacheWriteCostPer1M
		if m.Provider == "" {
			m.Provider = info.Provider
		}
	}

	return m
}

// messageEnd learns the cache TTL in use from each response's usage.
func messageEnd(p *engine.State) sdk.EventFunc {
	return func(_ sdk.Context, data map[string]any) (any, error) {
		p.MessageEnd(data)

		return noResult()
	}
}

// sessionCompact marks the cached prefix as lost by a compaction, so pending prunes ride along on the next request.
func sessionCompact(p *engine.State) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		p.Invalidate()
		publish(ctx, p)

		return noResult()
	}
}

// modelSelect marks the cached prefix as lost by a model change, so pending prunes ride along on the next request.
func modelSelect(p *engine.State) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		p.Invalidate()
		publish(ctx, p)

		return noResult()
	}
}

// agentEnd saves the statistics and applies the context cap: when the run left the context above the cap, it compacts,
// as PiG's own auto-compaction would.
func agentEnd(p *engine.State) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		defer publish(ctx, p)

		st, ok := p.StatsToSave()
		if ok {
			err := ctx.AppendEntry(engine.StatsType, st)
			if err != nil {
				debugf("save stats: %v", err)
			}
		}

		usage, err := ctx.GetContextUsage()
		if err != nil || usage == nil {
			return noResult()
		}

		allowed := func() bool {
			all, err := ctx.GetSettings()

			return err != nil || engine.CompactionAllowed(all, ctx.ModelProvider(), ctx.Model())
		}

		start, ok := p.BeginCap(usage.Tokens, usage.ContextWindow, allowed)
		if !ok {
			return noResult()
		}

		done := func() {
			p.EndCap()
			publish(ctx, p)
		}

		if ctx.HasUI() {
			ctx.Notify(fmt.Sprintf("Context %s is past the %s cap: compacting.",
				engine.Short(start.Tokens), engine.Short(start.Limit)), "info")
		}

		ctx.CompactWithOptions(sdk.CompactOptions{
			OnComplete: func(map[string]any) { done() },
			OnError: func(err error) {
				debugf("context cap compaction: %v", err)
				done()
			},
		})

		return noResult()
	}
}

// publish emits the report on the event bus when it changed since the last one.
func publish(ctx sdk.Context, p *engine.State) {
	window, used := 0, (*int)(nil)

	usage, err := ctx.GetContextUsage()
	if err == nil && usage != nil {
		window, used = usage.ContextWindow, usage.Tokens
	}

	body, err := json.Marshal(reportOf(p.Figures(window, used), p.Pruned()))
	if err != nil || !p.Changed(body) {
		return
	}

	_ = ctx.Events().Emit(PruneChannel, json.RawMessage(body))
}

// reportOf is the published shape of the figures and the pruned calls.
func reportOf(f engine.Figures, pruned []engine.Pruned) Report {
	return Report{
		Pruned:  callsOf(pruned),
		Enabled: f.Enabled, Paused: f.Paused, Requests: f.Requests,
		Profile: Profile{
			Name: f.ProfileName, Read: f.Read, Write: f.Write, TTLSeconds: int(f.TTL.Seconds()),
			TTLObserved: f.TTLObserved, Known: f.Known,
		},
		Cache: Cache{State: f.CacheState, LastResponseAt: f.LastResponseAt},
		Applied: Applied{
			Results: f.Results, LastRequest: f.LastRequest, Tokens: f.Tokens, ByKind: f.ByKind,
			FreeBatches: f.FreeBatches, WarmBatches: f.WarmBatches,
		},
		Pending:  Pending{Results: f.PendingResults, Tokens: f.PendingTokens},
		Decision: Decision{Apply: f.Apply, Warm: f.Warm, Reason: f.Reason},
		Cap: Cap{
			Enabled: f.CapEnabled, Active: f.CapActive, MaxTokens: f.MaxTokens, Window: f.Window, Used: f.Used,
			Percent: f.Percent, Compacting: f.Compacting, Compactions: f.Compactions,
		},
		Compress: Compress{Enabled: f.CompressEnabled, Results: f.CompressResults},
	}
}

// statusKey is the footer status entry this extension owns.
const statusKey = "crush-cache-aware-prune"

// showStatus puts what pruning did in the footer, or clears it.
func showStatus(ctx sdk.Context, p *engine.State) {
	if !ctx.HasUI() {
		return
	}

	text := p.StatusText()
	if text == "" {
		ctx.ClearStatus(statusKey)

		return
	}

	ctx.SetStatus(statusKey, text)
}

// noResult is what an event handler returns when it changes nothing.
func noResult() (any, error) {
	return nil, nil //nolint:nilnil // PiG's handler signature
}

// debugf writes to stderr when PIG_CRUSH_PRUNE_DEBUG is set.
func debugf(format string, args ...any) {
	if os.Getenv("PIG_CRUSH_PRUNE_DEBUG") != "" {
		// Nowhere to report a failed log write.
		_, _ = fmt.Fprintf(os.Stderr, "crush-cache-aware-prune: "+format+"\n", args...)
	}
}

// callsOf is the published shape of the pruned calls.
func callsOf(pruned []engine.Pruned) []Call {
	calls := make([]Call, 0, len(pruned))
	for _, p := range pruned {
		calls = append(calls, Call{ID: p.ID, Tool: p.Tool, Target: p.Target, Kind: p.Kind, Turn: p.Turn, Tokens: p.Tokens})
	}

	return calls
}

// Extension is the factory PiG calls: it builds the extension that prunes stale tool output from each request, caps the
// context, offers the crush_compress tool and the /prune command, and publishes its figures.
func Extension() *sdk.Extension {
	state := engine.NewState()
	cwd, _ := os.Getwd()
	dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
	state.UseSettings(dir, cwd)

	e := sdk.New("crush-cache-aware-prune")
	e.OnEvent(sdk.EventSessionStart, sessionStart(state))
	e.OnEvent(sdk.EventContext, contextEvent(state))
	e.OnEvent(sdk.EventMessageEnd, messageEnd(state))
	e.OnEvent(sdk.EventAgentEnd, agentEnd(state))
	e.OnEvent(sdk.EventSessionCompact, sessionCompact(state))
	e.OnEvent(sdk.EventModelSelect, modelSelect(state))
	e.RegisterCommand("prune", sdk.CommandOptions{
		Description: pruneDescription, Handler: pruneCommand(state), GetArgumentCompletions: pruneCompletions,
	})
	e.RegisterTool(compressTool(state))
	e.ToolRenderer(cardResolver)

	return e
}

// Channels on the event bus. The crush extension relays the report and the pages into the live file.
const (
	// PruneChannel carries pruning reports to the frontend.
	PruneChannel = "pig-crush:prune"
	// PruneRequest asks the extension to publish its report again.
	PruneRequest = "pig-crush:prune:request"
)

// Report is what the extension publishes on pruneChannel and the crush extension writes as the live file's "prune"
// object (frontend/sidebar.Live reads it). Tokens are PiG's estimate, characters over four.
type Report struct {
	Enabled bool `json:"enabled"` // pruning on in the settings
	Paused  bool `json:"paused"`  // /prune off

	Profile  Profile  `json:"profile"`
	Cache    Cache    `json:"cache"`
	Applied  Applied  `json:"applied"`
	Pending  Pending  `json:"pending"`
	Decision Decision `json:"decision"`
	Requests int      `json:"requests"` // requests the extension saw
	Cap      Cap      `json:"cap"`
	Compress Compress `json:"compress"`
	Pruned   []Call   `json:"pruned,omitempty"` // the calls the last request carried as placeholders, oldest first
}

// Call is one pruned tool call the restore overlay lists: Tokens is the size of its full result, Turn the user turn it
// was made in, from 1, and Target the file it read or wrote. /prune restore with its ID brings the result back.
type Call struct {
	ID     string `json:"id"`
	Tool   string `json:"tool"`
	Target string `json:"target,omitempty"`
	Kind   string `json:"kind"`
	Turn   int    `json:"turn"`
	Tokens int    `json:"tokens"`
}

// Profile says how the active model's cache is priced; Read and Write are multiples of the input price.
type Profile struct {
	Name        string  `json:"name"`
	Read        float64 `json:"read"`
	Write       float64 `json:"write"`
	TTLSeconds  int     `json:"ttlSeconds"`
	TTLObserved bool    `json:"ttlObserved"` // the TTL came from a response, not from the provider's default
	Known       bool    `json:"known"`       // false: the prices are guesses, so no warm prunes
}

// Cache is the cache state when the Report was made: state is "warm", "cold", "invalidated" or "unknown".
type Cache struct {
	State          string `json:"state"`
	LastResponseAt int64  `json:"lastResponseAt,omitempty"`
}

// Applied is what pruning removed.
type Applied struct {
	Results     map[string]int `json:"results"`
	LastRequest int            `json:"lastRequest"`
	Tokens      int            `json:"tokens"`
	ByKind      map[string]int `json:"byKind"`
	FreeBatches int            `json:"freeBatches"` // applied at a free moment
	WarmBatches int            `json:"warmBatches"` // applied while warm, paying a rebuild
}

// Pending is what waits for the gate.
type Pending struct {
	Results int `json:"results"`
	Tokens  int `json:"tokens"`
}

// Decision is the gate's last verdict, with its reason in words.
type Decision struct {
	Apply  bool   `json:"apply"`
	Warm   bool   `json:"warm"`
	Reason string `json:"reason,omitempty"`
}

// Cap is the context cap: Active is true when the model's window is larger than MaxTokens, and Percent is Used over
// MaxTokens (above 100 until the next run end compacts).
type Cap struct {
	Enabled     bool    `json:"enabled"`
	Active      bool    `json:"active"`
	MaxTokens   int     `json:"maxTokens"`
	Window      int     `json:"window,omitempty"`
	Used        int     `json:"used,omitempty"`
	Percent     float64 `json:"percent,omitempty"`
	Compacting  bool    `json:"compacting"`
	Compactions int     `json:"compactions"` // started by the cap in this process
}

// Compress is the optional tool: Results counts the outputs it replaced.
type Compress struct {
	Enabled bool `json:"enabled"`
	Results int  `json:"results"`
}

// Tab is the settings page's schema, [settingspage.Tab].
type Tab = settingspage.Tab

// TabGroup is a titled group of settings, [settingspage.Group].
type TabGroup = settingspage.Group

// TabField is one setting, [settingspage.Field].
type TabField = settingspage.Field

const (
	typeBool, typeInt, typeList = "bool", "int", "list"
	groupPruning                = "Pruning"
	tabOrder                    = 40 // after pig-crush's own tabs

	maxCap        = 1_000_000
	capStep       = 25_000
	maxMinTokens  = 10_000
	maxMargin     = 20
	maxTurns      = 50
	maxHorizon    = 100
	minTokensStep = 50
)

// announcer announces the page when a session starts and whenever it is asked for (the crush extension may subscribe
// after this one started). Without pig-crush nobody listens.
func announcer(p *engine.State) func(sdk.Context) {
	var pages settingspage.Announcer

	return func(ctx sdk.Context) {
		dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults

		page, ok := settingsPageFor(p, dir)
		if !ok {
			return
		}

		if cwd := ctx.Cwd(); cwd != "" {
			page.Project = engine.ProjectPath(cwd)
		}

		pages.Announce(ctx, page)
	}
}

// settingsPageFor is the /settings page for agentDir; ok is false without an agent directory.
func settingsPageFor(_ *engine.State, agentDir string) (Tab, bool) {
	if agentDir == "" {
		return Tab{}, false
	}

	return settingsPage(engine.GlobalPath(agentDir)), true
}

// settingsPage is the page for the global file at file; a project file still wins for the keys it sets.
func settingsPage(file string) Tab {
	d := engine.Defaults()

	return Tab{
		ID: "crush-cache-aware-prune", Title: "Pruning", Order: tabOrder, File: file,
		Note:   "Saved to " + file + ". Applies from the next request; the compress tool from the next session.",
		Groups: []TabGroup{pruningGroup(d), protectGroup(d), gateGroup(d), capGroup(d)},
	}
}

func pruningGroup(d engine.Settings) TabGroup {
	return TabGroup{Title: groupPruning, Fields: []TabField{
		{
			Key: "enabled", Label: "Pruning", Type: typeBool, Default: d.Enabled,
			Help: "Replace stale tool output with short placeholders. The context cap has its own switch.",
		},
		{
			Key: "strategies.dedupe", Label: "Repeated calls", Type: typeBool, Default: d.Strategies.Dedupe,
			Help: "Prune results repeated by a later identical call.",
		},
		{
			Key: "strategies.dedupeTools", Label: "Repeat tools", Type: typeList, Default: d.Strategies.DedupeTools,
			Help: "Tools whose identical calls count as duplicates.",
		},
		{
			Key: "strategies.superseded", Label: "Superseded reads", Type: typeBool, Default: d.Strategies.Superseded,
			Help: "Prune reads replaced by a later whole-file read or write.",
		},
		{
			Key: "strategies.errors", Label: "Failed calls", Type: typeBool, Default: d.Strategies.Errors,
			Help: "Prune the output of failed calls.",
		},
		{
			Key: "strategies.errorMinTurns", Label: "Failure age", Type: typeInt, Min: 1, Max: maxTurns,
			Default: d.Strategies.ErrorMinTurns, Help: "User turns a failure must be old before it is pruned.",
		},
	}}
}

func protectGroup(d engine.Settings) TabGroup {
	return TabGroup{Title: "Protect", Fields: []TabField{
		{
			Key: "protect.recentTurns", Label: "Recent turns", Type: typeInt, Min: 0, Max: maxTurns,
			Default: d.Protect.RecentTurns, Help: "Latest user turns that are never pruned.",
		},
		{
			Key: "protect.tools", Label: "Protected tools", Type: typeList, Default: d.Protect.Tools,
			Help: "Tools never pruned, added to the built-in list (edit, write, todo, ask, skill and others).",
		},
		{
			Key: "protect.paths", Label: "Protected paths", Type: typeList, Default: d.Protect.Paths,
			Help: "Globs of files whose reads are never pruned; * and ? stay in a segment, ** crosses.",
		},
		{
			Key: "protect.minTokens", Label: "Smallest result", Type: typeInt, Min: 0, Max: maxMinTokens, Step: minTokensStep,
			Default: d.Protect.MinTokens, Help: "Results below this many tokens are left alone.",
		},
	}}
}

func gateGroup(d engine.Settings) TabGroup {
	return TabGroup{Title: "Cache gate", Fields: []TabField{
		{
			Key: "gate.horizon", Label: "Horizon", Type: typeInt, Min: 1, Max: maxHorizon, Default: d.Gate.Horizon,
			Help: "Later requests the saving is counted over.",
		},
		{
			Key: "gate.margin", Label: "Margin", Type: typeInt, Min: 1, Max: maxMargin, Default: int(d.Gate.Margin),
			Help: "How many times the saving must exceed the cache rebuild.",
		},
		{
			Key: "gate.warmPrunes", Label: "Prune warm cache", Type: typeBool, Default: d.Gate.WarmPrunes,
			Help: "Allow prunes that pay off while the cache is warm. Off: only at free moments.",
		},
	}}
}

func capGroup(d engine.Settings) TabGroup {
	return TabGroup{Title: "Context cap and compress", Fields: []TabField{
		{
			Key: "contextCap.enabled", Label: "Context cap", Type: typeBool, Default: d.ContextCap.Enabled,
			Help: "Compact long-window models early, at the end of a run.",
		},
		{
			Key: "contextCap.maxTokens", Label: "Cap tokens", Type: typeInt, Min: engine.MinCap, Max: maxCap, Step: capStep,
			Default: d.ContextCap.MaxTokens, Help: "The context size that triggers the compaction.",
		},
		{
			Key: "compress.enabled", Label: "Compress tool", Type: typeBool, Default: d.Compress.Enabled,
			Help: "Offer the model a tool that replaces finished explorations with its own summary.",
		},
	}}
}

const typeKey = "type"

// compressTool is crush_compress: replace earlier tool outputs with the model's summary.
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
