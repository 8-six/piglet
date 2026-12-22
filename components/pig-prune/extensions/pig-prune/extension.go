// Package pigprune is the pig-prune extension of truffle: it replaces stale tool output
// with short placeholders when that costs no prompt-cache rebuild, caps the context of long-window models, offers the
// optional compress tool and the recall tool over compacted history, owns the "Pruning" settings page and publishes
// its figures for the live file.
package pigprune

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/8-six/truffle/extensions/pig-kit/settingspage"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-prune/internal/engine"
)

const tokenDim = "dim"

var (
	errSetUsage  = errors.New("usage: /prune set <key> <value>")
	errHandUsage = errors.New("usage: /prune hand <call id>")
)

// cardResolver gives compress a result renderer; every other tool keeps what the remaining resolvers choose.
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

// timerHandle is one scheduled timer, abstracted so tests can fire it without sleeping.
type timerHandle interface{ Stop() }

// timerScheduler schedules timers and reports the time; production uses time.AfterFunc and time.Now.
type timerScheduler interface {
	AfterFunc(delay time.Duration, fn func()) timerHandle
	Now() time.Time
}

type wallClock struct{}

//nolint:ireturn // the clock interface lets tests fire timers
func (wallClock) AfterFunc(delay time.Duration, fn func()) timerHandle {
	return wallTimer{timer: time.AfterFunc(delay, fn)}
}

func (wallClock) Now() time.Time { return time.Now() }

type wallTimer struct{ timer *time.Timer }

func (t wallTimer) Stop() { t.timer.Stop() }

// preExpiryTimer owns the single pre-expiry compaction timer. It starts in session_start and stops in session_shutdown;
// the factory only builds it. Activity cancels any armed timer, and only a started timer arms.
type preExpiryTimer struct {
	mu     sync.Mutex // guards timer, active and gen
	clock  timerScheduler
	timer  timerHandle
	active bool
	gen    int
}

func newPreExpiryTimer(clock timerScheduler) *preExpiryTimer {
	if clock == nil {
		clock = wallClock{}
	}

	return &preExpiryTimer{clock: clock}
}

// start activates the timer for a session; repeated starts are safe.
func (t *preExpiryTimer) start() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.active = true
	t.gen++
	t.stopLocked()
}

// stop deactivates the timer for session_shutdown; repeated stops are safe.
func (t *preExpiryTimer) stop() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.active = false
	t.gen++
	t.stopLocked()
}

func (t *preExpiryTimer) now() time.Time { return t.clock.Now() }

func (t *preExpiryTimer) set(delay time.Duration, fn func()) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if !t.active {
		return
	}

	t.stopLocked()
	gen := t.gen

	t.timer = t.clock.AfterFunc(delay, func() {
		t.mu.Lock()
		if !t.active || t.gen != gen {
			t.mu.Unlock()

			return
		}

		t.timer = nil
		t.mu.Unlock()

		fn()
	})
}

func (t *preExpiryTimer) cancel() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.gen++
	t.stopLocked()
}

func (t *preExpiryTimer) stopLocked() {
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
}

// pruneDescription is /prune's help line.
const pruneDescription = "Context pruning: /prune now|on|off|reload|status|stats|set <key> <value>|" +
	"hand <call id>|restore <call id>"

// pruneCommand is /prune's command handler: silent flags, settings reload/set, hand prune, restore, status and stats.
func pruneCommand(p *engine.State, timer *preExpiryTimer) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		timer.cancel()
		p.CancelPreExpiry()

		err := runPrune(ctx, p, args)
		showStatus(ctx, p)
		publish(ctx, p)

		return err
	}
}

// restoreArg is the /prune subcommand the restore overlay sends.
const restoreArg = "restore"

func runPrune(ctx sdk.Context, p *engine.State, args string) error {
	trimmed := strings.TrimSpace(args)
	sub, rest, _ := strings.Cut(trimmed, " ")
	rest = strings.TrimSpace(rest)

	switch sub {
	case restoreArg:
		return restorePrune(ctx, p, rest)
	case "hand":
		return handPrune(ctx, p, rest)
	case "set":
		return setPrune(ctx, p, rest)
	case "reload":
		return reloadPrune(ctx, p)
	case "status":
		return statusPrune(ctx, p)
	case "stats":
		return statsPrune(ctx, p)
	default:
		return p.Command(args)
	}
}

func restorePrune(ctx sdk.Context, p *engine.State, id string) error {
	e, err := p.Unprune(id)
	if err != nil {
		return err
	}

	err = ctx.AppendEntry(engine.EntryType, e)
	if err != nil {
		return fmt.Errorf("save the restore of %s: %w", id, err)
	}

	return nil
}

func setPrune(ctx sdk.Context, p *engine.State, rest string) error {
	key, value, _ := strings.Cut(rest, " ")
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)

	if key == "" || value == "" {
		return errSetUsage
	}

	err := p.SetSetting(key, value)
	if err != nil {
		return err
	}

	checkProtectedTools(ctx, p)

	if ctx.HasUI() {
		ctx.Notify("Set "+key+" = "+value, "info")
	}

	return nil
}

func reloadPrune(ctx sdk.Context, p *engine.State) error {
	err := p.ReloadSettings()
	if err != nil {
		return err
	}

	checkProtectedTools(ctx, p)

	if ctx.HasUI() {
		ctx.Notify("Pruning settings reloaded.", "info")
	}

	return nil
}

func statusPrune(ctx sdk.Context, p *engine.State) error {
	if !ctx.HasUI() {
		return nil
	}

	window, used := 0, (*int)(nil)

	usage, err := ctx.GetContextUsage()
	if err == nil && usage != nil {
		window, used = usage.ContextWindow, usage.Tokens
	}

	model := modelOf(ctx)
	host, _ := hostCompaction(ctx, model)
	ctx.Notify(p.StatusReport(model, window, used, host), "info")

	return nil
}

func statsPrune(ctx sdk.Context, p *engine.State) error {
	if ctx.HasUI() {
		ctx.Notify(p.StatsReport(), "info")
	}

	return nil
}

// handPrune confirms a warm hand prune when the UI can ask, then saves the hand prune entry.
func handPrune(ctx sdk.Context, p *engine.State, id string) error {
	if id == "" {
		return errHandUsage
	}

	target, err := p.HandTarget(id)
	if err != nil {
		return err
	}

	if target.Warm && ctx.HasUI() {
		answer, err := ctx.Confirm("Prune while the cache is warm?",
			fmt.Sprintf("Pruning %s (%s, %s tokens) invalidates the warm prompt cache and pays a rebuild on the next request.",
				target.ID, target.Tool, engine.Short(target.Tokens)))
		if err != nil {
			return err
		}

		confirmed, _ := answer.(bool)
		if !confirmed {
			return nil
		}
	}

	e, err := p.HandPrune(id)
	if err != nil {
		return err
	}

	err = ctx.AppendEntry(engine.EntryType, e)
	if err != nil {
		return fmt.Errorf("save the hand prune of %s: %w", id, err)
	}

	return nil
}

// sessionStart rereads the settings for the session's directory, starts the pre-expiry timer, rebuilds the state
// from the active branch, checks the protected tools against the session registry, announces the settings page and
// publishes the report.
func sessionStart(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	var once sync.Once

	announce := announcer(p)

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		timer.start()
		p.CancelPreExpiry()

		dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
		p.UseSettings(dir, ctx.Cwd())

		p.Restore(branchRaws(ctx))
		checkProtectedTools(ctx, p)

		failure := p.SettingsFailure()
		if failure != nil && ctx.HasUI() {
			ctx.Notify(fmt.Sprintf("pig-prune: %v", failure), "warning")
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

		schedulePreExpiry(ctx, p, timer)
		publish(ctx, p)

		return noResult()
	}
}

// branchRaws reads the active branch as raw JSON entries, so restored placeholders and queues follow forks and tree
// navigation instead of leaking entries from other branches.
func branchRaws(ctx sdk.Context) []json.RawMessage {
	branch, err := ctx.SessionManager().GetBranch(nil)
	if err != nil {
		debugf("read session branch: %v", err)

		return nil
	}

	raws := make([]json.RawMessage, 0, len(branch))
	for _, entry := range branch {
		raw, err := json.Marshal(entry)
		if err != nil {
			debugf("encode session branch entry: %v", err)

			continue
		}

		raws = append(raws, raw)
	}

	return raws
}

// observeBranchUsage folds cache_warm usage entries and assistant usage from the active branch into the live state,
// so PiG's idle cache warner's real writes count as refreshes and TTL observations.
func observeBranchUsage(ctx sdk.Context, p *engine.State) {
	if raws := branchRaws(ctx); len(raws) > 0 {
		p.ObserveUsage(raws)
	}
}

// checkProtectedTools warns when a protected name, including user additions, is not in the running session's tool
// registry, so a renamed tool cannot silently lose its protection.
func checkProtectedTools(ctx sdk.Context, p *engine.State) {
	tools, err := ctx.GetAllTools()
	if err != nil {
		debugf("list session tools: %v", err)

		return
	}

	registered := make(map[string]bool, len(tools))
	for _, tool := range tools {
		registered[tool.Name] = true
	}

	missing := engine.MissingProtectedTools(p.ProtectedToolNames(), registered)
	if len(missing) > 0 && ctx.HasUI() {
		ctx.Notify("pig-prune: protected tools are not registered: "+strings.Join(missing, ", "), "warning")
	}
}

// hostCompaction reads PiG's compaction settings for model; false means settings could not be read or were invalid
// or disabled, so callers fail closed.
func hostCompaction(ctx sdk.Context, model engine.Model) (engine.CompactionSettings, bool) {
	all, err := ctx.GetSettings()

	return engine.PiGCompaction(all, err, model.Provider, model.ID)
}

func hostWarming(ctx sdk.Context) engine.CacheWarming {
	all, err := ctx.GetSettings()

	return engine.PiGCacheWarming(all, err)
}

// isIdleAndNoPending reports whether a pre-expiry compaction may start now. Host failures are treated as not idle so
// the extension never compacts while a turn or queued message is still active.
func isIdleAndNoPending(ctx sdk.Context) bool {
	idle, err := ctx.IsIdle()
	if err != nil || !idle {
		return false
	}

	pending, err := ctx.HasPendingMessages()
	if err != nil || pending {
		return false
	}

	return true
}

// contextEvent rewrites the messages of each request: applied prunes always, new ones when the gate allows, and
// persists queued compressions and nudges.
func contextEvent(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		timer.cancel()
		observeBranchUsage(ctx, p)

		messages, _ := data["messages"].([]any)
		model := modelOf(ctx)
		window := 0

		usage, err := ctx.GetContextUsage()
		if err == nil && usage != nil {
			window = usage.ContextWindow
		}

		host, _ := hostCompaction(ctx, model)
		req := engine.Request{
			Messages: messages, Model: model, CurrentProvider: model.Provider, CurrentModel: model.ID,
			Window: window, Host: host,
		}

		res := p.Rewrite(req)
		if res.Nudge != nil {
			deliverNudge(ctx, *res.Nudge)
		}

		saveResult(ctx, res)

		showStatus(ctx, p)
		publish(ctx, p)

		if res.Messages != nil {
			messages = res.Messages
		}

		if annotated, ok := recallNote(ctx, messages); ok {
			return map[string]any{"messages": annotated}, nil
		}

		if res.Messages == nil {
			return noResult()
		}

		return map[string]any{"messages": res.Messages}, nil
	}
}

// nudgeSendOptions delivers a nudge at the end of the next prompt without starting a turn.
func nudgeSendOptions() sdk.SendMessageOptions {
	return sdk.SendMessageOptions{DeliverAs: "nextTurn", TriggerTurn: sdk.Bool(false)}
}

// deliverNudge queues the compression nudge for the next turn; it never starts a turn itself.
func deliverNudge(ctx sdk.Context, nudge engine.Nudge) {
	err := ctx.SendMessage(engine.NudgeCustomType, nudge.Text, false, nudgeSendOptions())
	if err != nil {
		debugf("send nudge: %v", err)
	}
}

// saveResult persists the entries a rewrite produced.
func saveResult(ctx sdk.Context, res engine.Result) {
	if res.Save != nil {
		err := ctx.AppendEntry(engine.EntryType, *res.Save)
		if err != nil {
			debugf("save prunes: %v", err)
		}
	}

	if res.Queue != nil {
		err := ctx.AppendEntry(engine.QueueType, *res.Queue)
		if err != nil {
			debugf("save compress queue: %v", err)
		}
	}

	if res.Nudge != nil {
		err := ctx.AppendEntry(engine.NudgeType, *res.Nudge)
		if err != nil {
			debugf("save nudge: %v", err)
		}
	}
}

// modelOf is the active model with its cache prices from PiG's registry and its current provider/model identity.
func modelOf(ctx sdk.Context) engine.Model {
	m := engine.Model{Provider: ctx.ModelProvider(), ID: ctx.Model()}

	info, err := ctx.GetModelInfo()
	if err == nil && info != nil {
		m.Input, m.CacheRead, m.CacheWrite = info.InputCostPer1M, info.CacheReadCostPer1M, info.CacheWriteCostPer1M
		if m.Provider == "" {
			m.Provider = info.Provider
		}

		if m.ID == "" {
			m.ID = info.ID
		}
	}

	return m
}

// messageEnd learns the cache TTL in use from each response's usage and cancels pending pre-expiry compaction.
func messageEnd(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(_ sdk.Context, data map[string]any) (any, error) {
		timer.cancel()
		p.CancelPreExpiry()
		p.MessageEnd(data)

		return noResult()
	}
}

// sessionTree restores the placeholders, queue and nudges of the newly active branch after tree navigation or a fork
// switch, cancels any pending pre-expiry compaction and schedules it again when the branch is idle.
func sessionTree(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		timer.cancel()
		p.CancelPreExpiry()
		p.Restore(branchRaws(ctx))
		schedulePreExpiry(ctx, p, timer)
		publish(ctx, p)

		return noResult()
	}
}

// sessionCompact marks the cached prefix as lost by a compaction, so pending prunes ride along on the next request.
// PiG fires session_compact only after the compaction entry is stored; failed compactions are deliberately ignored.
func sessionCompact(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		timer.cancel()
		p.CancelPreExpiry()
		p.Invalidate()
		p.ResetUsageBaseline()
		publish(ctx, p)

		return noResult()
	}
}

// modelSelect re-keys the observed TTL and cached profile to the new model the handler sees, marks the cached prefix
// as lost by a model change so pending prunes ride along on the next request, and resets the usage baseline.
func modelSelect(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		timer.cancel()
		p.CancelPreExpiry()
		p.SelectModel(modelOf(ctx))
		p.Invalidate()
		p.ResetUsageBaseline()
		publish(ctx, p)

		return noResult()
	}
}

// sessionShutdown stops the pre-expiry timer; repeated shutdowns are safe.
func sessionShutdown(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(_ sdk.Context, _ map[string]any) (any, error) {
		timer.stop()
		p.CancelPreExpiry()

		return noResult()
	}
}

// agentSettled saves the statistics, flushes queued compressions at a free moment, applies the context cap, and
// schedules pre-expiry compaction when idle. It runs at agent_settled after retries, compaction and queued
// continuations have fully stopped, not at the earlier agent_end.
func agentSettled(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		defer publish(ctx, p)

		timer.cancel()
		p.CancelPreExpiry()
		observeBranchUsage(ctx, p)

		st, ok := p.StatsToSave()
		if ok {
			err := ctx.AppendEntry(engine.StatsType, st)
			if err != nil {
				debugf("save stats: %v", err)
			}
		}

		model := modelOf(ctx)
		saveQueueFlush(ctx, p, model, timer.now())

		usage, err := ctx.GetContextUsage()
		if err != nil || usage == nil {
			return noResult()
		}

		hostAllowed := func() (engine.CompactionSettings, bool) { return hostCompaction(ctx, model) }
		if start, ok := p.BeginCap(usage.Tokens, usage.ContextWindow, hostAllowed); ok {
			startCapCompaction(ctx, p, start)

			return noResult()
		}

		if usage.Tokens == nil || !isIdleAndNoPending(ctx) {
			return noResult()
		}

		pre, ok := p.SchedulePreExpiry(model, timer.now(), *usage.Tokens, hostWarming(ctx))
		if !ok {
			return noResult()
		}

		tokens := *usage.Tokens

		timer.set(pre.Delay, func() { runPreExpiry(ctx, p, timer, pre.Gen, tokens) })
		showStatus(ctx, p)

		return noResult()
	}
}

// schedulePreExpiry arms the pre-expiry timer from the session's current context usage when idle.
func schedulePreExpiry(ctx sdk.Context, p *engine.State, timer *preExpiryTimer) {
	if !isIdleAndNoPending(ctx) {
		return
	}

	usage, err := ctx.GetContextUsage()
	if err != nil || usage == nil || usage.Tokens == nil {
		return
	}

	model := modelOf(ctx)

	pre, ok := p.SchedulePreExpiry(model, timer.now(), *usage.Tokens, hostWarming(ctx))
	if !ok {
		return
	}

	tokens := *usage.Tokens

	timer.set(pre.Delay, func() { runPreExpiry(ctx, p, timer, pre.Gen, tokens) })
}

// saveQueueFlush applies queued compressions at a settled free cache moment and saves both the applied batch and the
// cleared queue.
func saveQueueFlush(ctx sdk.Context, p *engine.State, model engine.Model, now time.Time) {
	entry, cleared := p.FlushQueue(model, now)
	if cleared == nil {
		return
	}

	if entry != nil {
		err := ctx.AppendEntry(engine.EntryType, *entry)
		if err != nil {
			debugf("save flushed queue prunes: %v", err)
		}
	}

	err := ctx.AppendEntry(engine.QueueType, *cleared)
	if err != nil {
		debugf("save cleared queue: %v", err)
	}
}

// startCapCompaction starts a context cap compaction and ends the cap flag when done.
func startCapCompaction(ctx sdk.Context, p *engine.State, start engine.CapStart) {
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
}

// runPreExpiry rechecks that the session is idle with no pending messages and that PiG still permits compaction,
// then starts the scheduled pre-expiry compaction.
func runPreExpiry(ctx sdk.Context, p *engine.State, timer *preExpiryTimer, gen, tokens int) {
	if !isIdleAndNoPending(ctx) {
		p.CancelPreExpiry()

		return
	}

	model := modelOf(ctx)
	allowed := func() bool {
		_, ok := hostCompaction(ctx, model)

		return ok
	}

	start, ok := p.BeginPreExpiry(gen, timer.now(), tokens, allowed)
	if !ok {
		return
	}

	done := func() {
		p.EndCap()
		publish(ctx, p)
	}

	if ctx.HasUI() {
		ctx.Notify(fmt.Sprintf("Compacting %s tokens before the prompt cache expires.", engine.Short(start.Tokens)), "info")
	}

	ctx.CompactWithOptions(sdk.CompactOptions{
		OnComplete: func(map[string]any) { done() },
		OnError: func(err error) {
			debugf("pre-expiry compaction: %v", err)
			done()
		},
	})
}

// activity cancels any pending pre-expiry compaction on session activity.
func activity(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(_ sdk.Context, _ map[string]any) (any, error) {
		timer.cancel()
		p.CancelPreExpiry()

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

	model := modelOf(ctx)
	host, _ := hostCompaction(ctx, model)

	body, err := json.Marshal(reportOf(p.Figures(model, window, used, host), p.Pruned()))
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
			RebuildCost: f.RebuildCost, NetSavings: f.NetSavings,
		},
		Pending: Pending{Results: f.PendingResults, Tokens: f.PendingTokens},
		Decision: Decision{
			Apply: f.Apply, Warm: f.Warm, Reason: f.Reason,
			Horizon: f.DecisionHorizon, Removed: f.DecisionRemoved, Tail: f.DecisionTail,
			Margin: f.DecisionMargin, Saving: f.DecisionSaving, Rebuild: f.DecisionRebuild,
			RebuildCost: f.DecisionPaid,
		},
		Cap: Cap{
			Enabled: f.CapEnabled, Active: f.CapActive, MaxTokens: f.MaxTokens, Window: f.Window, Used: f.Used,
			Percent: f.Percent, Compacting: f.Compacting, Compactions: f.Compactions,
			PreExpiries: f.PreExpiries,
		},
		Compress: Compress{
			Enabled: f.CompressEnabled, Results: f.CompressResults,
			Queued: f.QueuedCompress, QueuedTokens: f.QueuedTokens,
		},
		Nudge:    NudgeReport{Count: f.NudgeCount, LastTokens: f.LastNudgeTokens, LastAt: f.LastNudgeAt},
		Settings: SettingsStatus{Errors: f.SettingsErrors, UnknownKeys: f.SettingsUnknownKeys},
	}
}

// statusKey is the footer status entry this extension owns.
const statusKey = "pig-prune"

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

// debugf writes to stderr when PIG_PRUNE_DEBUG is set.
func debugf(format string, args ...any) {
	if os.Getenv("PIG_PRUNE_DEBUG") != "" {
		// Nowhere to report a failed log write.
		_, _ = fmt.Fprintf(os.Stderr, "pig-prune: "+format+"\n", args...)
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
// context, offers the compress tool and the /prune command, and publishes its figures.
func Extension() *sdk.Extension {
	return newExtension(wallClock{})
}

// newExtension builds the extension with the given timer clock; tests inject a fake clock to avoid sleeping.
func newExtension(clock timerScheduler) *sdk.Extension {
	state := engine.NewState()
	state.SetClock(clock.Now)

	cwd, _ := os.Getwd()
	dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
	state.UseSettings(dir, cwd)

	timer := newPreExpiryTimer(clock)

	e := sdk.New("pig-prune")
	e.OnEvent(sdk.EventSessionStart, sessionStart(state, timer))
	e.OnEvent(sdk.EventSessionTree, sessionTree(state, timer))
	e.OnEvent(sdk.EventContext, contextEvent(state, timer))
	e.OnEvent(sdk.EventMessageEnd, messageEnd(state, timer))
	e.OnEvent(sdk.EventAgentSettled, agentSettled(state, timer))
	e.OnEvent(sdk.EventSessionCompact, sessionCompact(state, timer))
	e.OnEvent(sdk.EventModelSelect, modelSelect(state, timer))
	e.OnEvent(sdk.EventSessionShutdown, sessionShutdown(state, timer))

	for _, event := range []string{
		sdk.EventUIPromptStart, sdk.EventInput, sdk.EventAgentStart, sdk.EventTurnStart, sdk.EventMessageStart,
		sdk.EventToolExecutionStart, sdk.EventToolExecutionEnd, sdk.EventUserBash,
	} {
		e.OnEvent(event, activity(state, timer))
	}

	e.RegisterCommand("prune", sdk.CommandOptions{
		Description: pruneDescription, Handler: pruneCommand(state, timer), GetArgumentCompletions: pruneCompletions,
	})
	e.RegisterTool(compressTool(state))
	e.RegisterTool(recallTool(state))
	e.ToolRenderer(cardResolver)

	return e
}

// Channels on the event bus. The truffle-core extension relays the report and the pages into the live file.
const (
	// PruneChannel carries pruning reports to the frontend.
	PruneChannel = "truffle:prune"
	// PruneRequest asks the extension to publish its report again.
	PruneRequest = "truffle:prune:request"
)

// Report is what the extension publishes on pruneChannel and truffle-core writes as the live file's "prune"
// object (frontend/livefile.Live reads it). Tokens are PiG's estimate, characters over four.
type Report struct {
	Enabled bool `json:"enabled"` // pruning on in the settings
	Paused  bool `json:"paused"`  // /prune off

	Profile  Profile        `json:"profile"`
	Cache    Cache          `json:"cache"`
	Applied  Applied        `json:"applied"`
	Pending  Pending        `json:"pending"`
	Decision Decision       `json:"decision"`
	Requests int            `json:"requests"` // requests the extension saw
	Cap      Cap            `json:"cap"`
	Compress Compress       `json:"compress"`
	Nudge    NudgeReport    `json:"nudge"`
	Settings SettingsStatus `json:"settings"`
	Pruned   []Call         `json:"pruned,omitempty"` // the calls the last request carried as placeholders, oldest first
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
	RebuildCost int            `json:"rebuildCost"` // cache-write token-equivalents paid by warm applies
	NetSavings  int            `json:"netSavings"`  // total saved tokens minus rebuild cost paid
}

// Pending is what waits for the gate.
type Pending struct {
	Results int `json:"results"`
	Tokens  int `json:"tokens"`
}

// Decision is the gate's last verdict, with its reason and the numbers it was computed from.
type Decision struct {
	Apply       bool    `json:"apply"`
	Warm        bool    `json:"warm"`
	Reason      string  `json:"reason,omitempty"`
	Horizon     int     `json:"horizon"`
	Removed     int     `json:"removed"`
	Tail        int     `json:"tail"`
	Margin      float64 `json:"margin"`
	Saving      float64 `json:"saving"`
	Rebuild     float64 `json:"rebuild"`
	RebuildCost int     `json:"rebuildCost"`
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
	PreExpiries int     `json:"preExpiries,omitempty"`
}

// Compress is the optional tool: Results counts the outputs it replaced, Queued what waits for a free moment.
type Compress struct {
	Enabled      bool `json:"enabled"`
	Results      int  `json:"results"`
	Queued       int  `json:"queued"`
	QueuedTokens int  `json:"queuedTokens"`
}

// NudgeReport is the compression nudge state: how many were placed and the last one's context tokens and time.
type NudgeReport struct {
	Count      int   `json:"count"`
	LastTokens int   `json:"lastTokens,omitempty"`
	LastAt     int64 `json:"lastAt,omitempty"`
}

// SettingsStatus lists the pruning settings validation errors and unknown keys, empty when the files are clean.
type SettingsStatus struct {
	Errors      []string `json:"errors,omitempty"`
	UnknownKeys []string `json:"unknownKeys,omitempty"`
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
	tabOrder                    = 40 // after truffle's own tabs

	maxCap        = 1_000_000
	capStep       = 25_000
	maxMinTokens  = 10_000
	maxMargin     = 20
	maxTurns      = 50
	maxHorizon    = 100
	minTokensStep = 50
)

// announcer announces the page when a session starts and whenever it is asked for (truffle-core may subscribe
// after this one started). Without truffle nobody listens.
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
		ID: "pig-prune", Title: "Pruning", Order: tabOrder, File: file,
		Note:   "Saved to " + file + ". Applies from the next request; the compress and recall tools from the next session.",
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
			Key: "strategies.errorMinTurns", Label: "Failure age", Type: typeInt, Min: 1, Max: maxTurns, Unit: "turns",
			Default: d.Strategies.ErrorMinTurns, Help: "User turns a failure must be old before it is pruned.",
		},
	}}
}

func protectGroup(d engine.Settings) TabGroup {
	return TabGroup{Title: "Protect", Fields: []TabField{
		{
			Key: "protect.recentTurns", Label: "Recent turns", Type: typeInt, Min: 0, Max: maxTurns, Unit: "turns",
			Default: d.Protect.RecentTurns, Help: "Latest user turns that are never pruned.",
		},
		{
			Key: "protect.tools", Label: "Protected tools", Type: typeList, Default: d.Protect.Tools,
			Help: "Tools never pruned, added to the built-in list (agent, ask, edit, goal, write, todo, " +
				"compress).",
		},
		{
			Key: "protect.paths", Label: "Protected paths", Type: typeList, Default: d.Protect.Paths,
			Help: "Globs of files whose reads are never pruned; * and ? stay in a segment, ** crosses.",
		},
		{
			Key: "protect.minTokens", Label: "Smallest result", Type: typeInt, Min: 0, Max: maxMinTokens, Step: minTokensStep,
			Unit: "tokens", Default: d.Protect.MinTokens, Help: "Results below this many tokens are left alone.",
		},
	}}
}

func gateGroup(d engine.Settings) TabGroup {
	return TabGroup{Title: "Cache gate", Fields: []TabField{
		{
			Key: "gate.horizon", Label: "Horizon", Type: typeInt, Min: 1, Max: maxHorizon, Unit: "requests",
			Default: d.Gate.Horizon,
			Help:    "Later requests the saving is counted over.",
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
			Key: "contextCap.maxTokens", Label: "Cap tokens", Type: typeInt, Min: 0, Max: maxCap, Step: capStep, Unit: "tokens",
			Default: d.ContextCap.MaxTokens,
			Help:    "Explicit cap in tokens; 0 derives it from the model's context window minus PiG's reserveTokens.",
		},
		{
			Key: "compress.enabled", Label: "Compress tool", Type: typeBool, Default: d.Compress.Enabled,
			Help: "Offer the model a tool that replaces finished explorations with its own summary.",
		},
		{
			Key: "recall.enabled", Label: "Recall tool", Type: typeBool, Default: d.Recall.Enabled,
			Help: "Offer the model a search of what compaction removed from its context, read from the session file.",
		},
	}}
}

const (
	typeKey        = "type"
	typeString     = "string"
	descriptionKey = "description"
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
