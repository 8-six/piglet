// Package crushproviderclaude is the crush-provider-claude extension of pig-crush: the bridge to Claude Code.
package crushproviderclaude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
	"github.com/8-six/pig-crush/extensions/crush-shared/webbus"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/accounts"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/bridge"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccproto"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/config"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/modelpolicy"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/promptcapture"
)

// app is the extension's state: the bridge, the loaded configuration and the plan of each account.
type app struct {
	// bridge runs Claude Code queries and handles session events.
	bridge *bridge.Bridge
	// config is claude.json as loaded at start.
	config config.Config
	// agentDir is "" outside a host (validate-only installs, tests).
	agentDir string
	// plans is nil when provider.plan is configured.
	plans *planCache

	mu      sync.Mutex // guards account
	account string     // the session's account profile, "" for the default login
}

// newApp loads the configuration, detects the plan and builds the bridge.
func newApp() *app {
	agentDir, _ := sdk.AgentDir()
	configDirName, _ := sdk.ConfigDirName()
	cfg := config.Load(agentDir)

	// Detected before the provider registers, since the plan decides which models get 1M.
	configured := cfg.Provider.Plan != nil
	if agentDir != "" && !configured {
		plan, err := bridge.DetectPlan(context.Background(), cfg.Provider)
		if err != nil {
			cfg.Problems = append(cfg.Problems, fmt.Sprintf("claude-bridge: plan detection failed: %v", err))
		}

		if plan != "" {
			cfg.Provider.Plan = &plan
		}
	}

	b := bridge.New(bridge.Deps{
		Config: cfg, AgentDir: agentDir, ConfigDirName: configDirName, Spawn: ccproto.Spawn, Now: time.Now,
		Debug: os.Getenv("CLAUDE_BRIDGE_DEBUG") == "1",
	})

	return &app{bridge: b, config: cfg, agentDir: agentDir, plans: newPlanCache(cfg.Provider, configured)}
}

// accountsFile is the file the account profiles are written to; "" outside a host.
func (a *app) accountsFile() string {
	if a.agentDir == "" {
		return ""
	}

	return config.GlobalConfigPath(a.agentDir)
}

// accountsSource is the file the account profiles are read from, which is the reference's older file while claude.json
// does not exist; "" outside a host.
func (a *app) accountsSource() string {
	if a.agentDir == "" {
		return ""
	}

	return config.ReadPath(a.agentDir)
}

// ClaudeCommand is /claude, the one command of the bridge: fast mode and the Claude accounts.
const (
	ClaudeCommand     = "claude"
	claudeDescription = "Claude Code: fast [on|off], account [name] [now], add <name>, remove <name>"
	defaultAccount    = "(default)"
)

// errClaudeUsage is what /claude answers to a subcommand it does not know.
var errClaudeUsage = errors.New("usage: /claude fast [on|off] | account [name] [now] | add <name> | remove <name>")

// claudeCommand is /claude <subcommand> [args].
func claudeCommand(a *app) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		sub, rest, _ := strings.Cut(strings.TrimSpace(args), " ")
		rest = strings.TrimSpace(rest)

		switch sub {
		case "fast":
			return fastCommand(a, ctx, rest)
		case "account":
			return accountCommand(a, ctx, rest)
		case "add":
			return addAccount(a, ctx, rest)
		case "remove":
			return removeAccount(a, ctx, rest)
		default:
			return errClaudeUsage
		}
	}
}

// errFastUsage is what /claude fast answers to an argument that is neither on nor off.
var errFastUsage = errors.New("usage: /claude fast [on|off]")

// fastCommand is /claude fast [on|off]; without an argument it toggles.
func fastCommand(a *app, ctx sdk.Context, arg string) error {
	switch arg {
	case "":
		a.bridge.SetFastMode(!a.bridge.FastMode())
	case "on":
		a.bridge.SetFastMode(true)
	case "off":
		a.bridge.SetFastMode(false)
	default:
		return errFastUsage
	}

	state := "off"
	if a.bridge.FastMode() {
		state = "on (from the next turn, on models that support it)"
	}

	ctx.Notify("Claude fast mode "+state, "info")

	return nil
}

// accountCommand is /claude account [name] [now].
func accountCommand(a *app, ctx sdk.Context, args string) error {
	if a.agentDir == "" {
		return errNoHost
	}

	cfg, err := accounts.Load(a.accountsSource())
	if err != nil {
		return fmt.Errorf("read the account profiles: %w", err)
	}

	if len(cfg.Profiles) == 0 {
		ctx.Notify("No Claude accounts yet: add one with /claude add <name>.", "info")

		return nil
	}

	name, when, _ := strings.Cut(args, " ")
	now := strings.TrimSpace(when) == "now"

	if name == "" {
		var picked bool

		name, now, picked, err = pickAccount(ctx, cfg, a.currentAccount())
		if err != nil || !picked {
			return err
		}
	}

	if name == defaultAccount {
		name = ""
	}

	err = accounts.SetWorkspace(a.accountsSource(), a.accountsFile(), ctx.Cwd(), name)
	if err != nil {
		return fmt.Errorf("record the account: %w", err)
	}

	shown := name
	if shown == "" {
		shown = "the default login"
	}

	if !now {
		ctx.Notify(fmt.Sprintf("This workspace uses %s from the next new session; this one keeps its account.", shown),
			"info")

		return nil
	}

	a.useAccount(ctx, cfg, name)
	ctx.Notify(fmt.Sprintf("This session now uses %s; the next turn starts Claude Code on it.", shown), "info")

	return nil
}

// errNoHost is the error of an account subcommand run without PiG's agent directory, where the profiles live.
var errNoHost = errors.New("Claude accounts need PiG's agent directory") //nolint:staticcheck

// pickAccount asks which profile to use, the current one marked, then whether to switch now.
//
//nolint:revive // the shape follows the reference
func pickAccount(ctx sdk.Context, cfg accounts.Config, current string) (name string, now, picked bool, err error) {
	names := append(cfg.Names(), defaultAccount)

	if !ctx.HasUI() {
		ctx.Notify("Claude accounts: "+strings.Join(names, ", "), "info")

		return "", false, false, nil
	}

	if current == "" {
		current = defaultAccount
	}

	choice, ok, err := ctx.Select("Claude account (now: "+current+")", names)
	if err != nil || !ok {
		return "", false, false, wrapPick(err)
	}

	name, _ = choice.(string)

	const nextSession, thisSession = "From the next new session", "Now, in this session"

	when, ok, err := ctx.Select("Switch to "+name, []string{thisSession, nextSession})
	if err != nil || !ok {
		return "", false, false, wrapPick(err)
	}

	return name, when == thisSession, true, nil
}

func wrapPick(err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("choose the account: %w", err)
}

// accountName is what an account may be called: it names its directory, so letters, digits, "-" and "_" only.
var accountName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// errAccountName is the error for a name accountName refuses.
var errAccountName = errors.New("an account name is 1 to 40 letters, digits, - or _")

// addAccount is /claude add <name>: a profile on a Claude config directory of its own, ~/.claude-<name>.
func addAccount(a *app, ctx sdk.Context, name string) error {
	if a.agentDir == "" {
		return errNoHost
	}

	if !accountName.MatchString(name) {
		return errAccountName
	}

	stored := "~/.claude-" + name

	err := accounts.AddProfile(a.accountsSource(), a.accountsFile(), name, stored)
	if err != nil {
		return fmt.Errorf("add the account: %w", err)
	}

	cfg, err := accounts.Load(a.accountsFile())
	if err != nil {
		return fmt.Errorf("read the account profiles: %w", err)
	}

	err = os.MkdirAll(cfg.Dir(name), 0o700)
	if err != nil {
		return fmt.Errorf("make the account directory: %w", err)
	}

	ctx.Notify(fmt.Sprintf("Added %s. Log in once in a terminal: CLAUDE_CONFIG_DIR=%s claude, then /login. "+
		"Use it with /claude account %s.", name, stored, name), "info")

	return nil
}

// removeAccount is /claude remove <name>: it forgets the profile and the workspaces that use it.
func removeAccount(a *app, ctx sdk.Context, name string) error {
	if a.agentDir == "" {
		return errNoHost
	}

	if name == "" {
		return errClaudeUsage
	}

	dir, err := accounts.RemoveProfile(a.accountsSource(), a.accountsFile(), name)
	if err != nil {
		return fmt.Errorf("remove the account: %w", err)
	}

	ctx.Notify(fmt.Sprintf("Removed %s. Its login stays in %s; delete that directory to log it out for good.", name,
		dir), "info")

	return nil
}

// account picks the session's account profile at session start: the one recorded in the session, else the workspace's.
func account(a *app) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		defer func() { _ = recover() }()

		cfg, err := accounts.Load(a.accountsSource())
		if err != nil || len(cfg.Profiles) == 0 {
			return nil, nil
		}

		branch, _ := ctx.SessionManager().GetBranch(nil)
		recorded := accounts.Recorded(branch)
		name, notice := cfg.Choose(ctx.Cwd(), recorded)

		id, _ := ctx.SessionManager().GetSessionID()
		a.bridge.SetAccountDir(id, cfg.Dir(name))
		a.adopt(ctx, cfg, name, recorded)

		if notice != "" && ctx.HasUI() {
			ctx.Notify(notice, "warning")
		}

		return nil, nil
	}
}

// useAccount moves the running session to profile name at once ("" for the default login): its live Claude Code is
// closed and the next turn starts on the new account.
func (a *app) useAccount(ctx sdk.Context, cfg accounts.Config, name string) {
	branch, _ := ctx.SessionManager().GetBranch(nil)
	id, _ := ctx.SessionManager().GetSessionID()

	a.bridge.SwitchAccount(id, cfg.Dir(name))
	a.adopt(ctx, cfg, name, accounts.Recorded(branch))
}

// adopt makes name the session's account: its plan names the usage events, and the session records it, so a resume
// keeps it, when it differs from the one recorded.
func (a *app) adopt(ctx sdk.Context, cfg accounts.Config, name, recorded string) {
	a.setAccount(name)

	if plan, ok := a.plans.forDir(cfg.Dir(name)); ok {
		a.bridge.SetPlan(plan)
	}

	if name != recorded {
		_ = ctx.AppendEntry(accounts.EntryType, map[string]any{"profile": name}) // the session entry is best effort
	}
}

// setAccount records the session's account profile.
func (a *app) setAccount(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.account = name
}

// currentAccount is the session's account profile, "" for the default login.
func (a *app) currentAccount() string {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.account
}

// beforeAgentStartInput extracts the prompt text and options from the event payload.
func beforeAgentStartInput(data map[string]any) (string, map[string]any) {
	prompt := ""

	switch sp := data["systemPrompt"].(type) {
	case interface{ Get() (string, error) }: // *sdk.SystemPrompt, which tests cannot construct
		if p, typed := sp.(*sdk.SystemPrompt); !typed || p != nil {
			prompt, _ = sp.Get()
		}
	case string:
		prompt = sp
	default:
	}

	return prompt, promptOptions(data["systemPromptOptions"])
}

// promptOptions copies systemPromptOptions with the SDK's ordered sections turned into the ordered slice the bridge
// takes.
func promptOptions(raw any) map[string]any {
	src, _ := raw.(map[string]any)
	if src == nil {
		return nil
	}

	out := maps.Clone(src)

	switch s := src["sections"].(type) {
	case *sdk.SystemPromptSections:
		if s != nil {
			out["sections"] = orderedSections(*s)
		}
	case sdk.SystemPromptSections:
		out["sections"] = orderedSections(s)
	default:
	}

	return out
}

func orderedSections(s sdk.SystemPromptSections) []promptcapture.Section {
	out := make([]promptcapture.Section, len(s))
	for i, sec := range s {
		out[i] = promptcapture.Section{Name: sec.Name, Text: sec.Value}
	}

	return out
}

// compactTag is the TypeScript's session_compact:${reason}:willRetry=${willRetry}: an absent value renders as undefined
// and a null one as null, as a template string renders them.
func compactTag(data map[string]any) string {
	show := func(key string) any {
		v, present := data[key]

		switch {
		case !present:
			return "undefined"
		case v == nil:
			return "null"
		}

		return v
	}

	return fmt.Sprintf("session_compact:%v:willRetry=%v", show("reason"), show("willRetry"))
}

// forward hands an event to the bridge. A panic is swallowed: an event handler must never fail the session.
func forward(fn func(h bridge.Host, data map[string]any)) sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		defer func() { _ = recover() }()

		fn(host{ctx}, data)

		return nil, nil
	}
}

// sessionStart tells the bridge why the session started and which session file it continues.
func sessionStart(a *app) sdk.EventFunc {
	return forward(func(h bridge.Host, data map[string]any) {
		reason, _ := data["reason"].(string)
		previous, _ := data["previousSessionFile"].(string)
		a.bridge.OnSessionStart(h, reason, previous)
	})
}

// beforeAgentStart hands the bridge the run's system prompt and its options.
func beforeAgentStart(a *app) sdk.EventFunc {
	return forward(func(h bridge.Host, data map[string]any) {
		prompt, options := beforeAgentStartInput(data)
		a.bridge.OnBeforeAgentStart(h, prompt, options)
	})
}

// sessionCompact tells the bridge a compaction finished, tagged as the TypeScript tags it.
func sessionCompact(a *app) sdk.EventFunc {
	return forward(func(h bridge.Host, data map[string]any) { a.bridge.OnSessionCompact(h, compactTag(data)) })
}

// call forwards an event that carries nothing the bridge reads.
func call(fn func(bridge.Host)) sdk.EventFunc {
	return forward(func(h bridge.Host, _ map[string]any) { fn(h) })
}

// bashTimeout is the timeout in seconds a bash call on a Claude model gets when it names none, which is Claude
// Code's default.
const bashTimeout = 120

// toolCall gives bash calls on Claude model a 120 s timeout: Claude Code models expect one (CC's default); PiG's bash
// has none.
func toolCall() sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		defer func() { _ = recover() }()

		defaultBashTimeout(data, ctx.ModelProvider())

		return nil, nil
	}
}

// defaultBashTimeout sets the timeout of the bash call in data and reports whether it did: only for a bash call on
// provider that names no timeout and is not a background call.
func defaultBashTimeout(data map[string]any, provider string) bool {
	input, _ := data["input"].(map[string]any)
	background, _ := input["background"].(bool)
	runInBackground, _ := input["run_in_background"].(bool)

	if !sdk.IsToolCallEventType("bash", data) || input == nil || input["timeout"] != nil ||
		background || runInBackground || provider != ProviderID {
		return false
	}

	input["timeout"] = bashTimeout

	return true
}

// The bus of crush-web-tools, which owns web_search and web_fetch (docs/ref/web-tools.md).
const (
	webAskChannel    = webbus.AskChannel
	webAnswerChannel = webbus.AnswerChannel
)

// webAnswer is the answer crush-web-tools reads.
type webAnswer = webbus.Answer

// webAnswerer subscribes once to the asks of crush-web-tools and answers each: not handled for a call no Claude Code
// query made, else handled and pending at once, then Claude Code's result when it arrives.
func webAnswerer(b *bridge.Bridge) sdk.EventFunc {
	var once sync.Once

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		once.Do(func() {
			// Events are best effort; without the bus the panel stays empty.
			_, _ = ctx.Events().On(webAskChannel, func(ctx sdk.Context, data any) error {
				return answerWebAsk(ctx.Events(), b, askedID(data))
			})
		})

		return nil, nil
	}
}

// emitter is the part of the event bus an answer needs.
type emitter interface {
	Emit(channel string, data any) error
}

func answerWebAsk(bus emitter, b *bridge.Bridge, id string) error {
	if id == "" || !b.HasWebCall(id) {
		return bus.Emit(webAnswerChannel, webAnswer{ToolCallID: id}) //nolint:wrapcheck // the bus's own error
	}

	err := bus.Emit(webAnswerChannel, webAnswer{ToolCallID: id, Handled: true, Pending: true})
	if err != nil {
		return err //nolint:wrapcheck // the bus's own error
	}

	go func() {
		ans := webAnswer{ToolCallID: id, Handled: true}

		ctx, cancel := context.WithTimeout(context.Background(), webResultTimeout)
		defer cancel()

		result, err := b.AwaitWebTool(ctx, id)

		switch {
		case err == nil:
			ans.Text, ans.IsError = result.Text, result.IsError
		case errors.Is(err, bridge.ErrNoWebCall):
			ans.Text, ans.IsError = "Claude Code is no longer running this call", true
		default:
			ans.Text, ans.IsError = err.Error(), true
		}

		_ = bus.Emit(webAnswerChannel, ans) // events are best effort; without the bus the panel stays empty
	}()

	return nil
}

// webResultTimeout bounds the wait for Claude Code's result; crush-web-tools gives up after the same time.
const webResultTimeout = 2 * time.Minute

func askedID(data any) string {
	var ask webbus.Ask

	raw, err := json.Marshal(data)
	if err == nil {
		_ = json.Unmarshal(raw, &ask) // malformed input keeps the zero value
	}

	return ask.ToolCallID
}

// Name is the extension's name, which PiG requires to equal its directory.
const Name = "crush-provider-claude"

// Extension is the factory PiG calls: it loads the configuration, detects the plan and registers the provider, the
// commands and the event handlers.
func Extension() *sdk.Extension {
	e := sdk.New(Name)
	register(e, newApp())

	return e
}

func register(e *sdk.Extension, a *app) {
	e.RegisterProvider(ProviderID, a.provider())

	e.Command(ClaudeCommand, claudeDescription, claudeCommand(a))

	b := a.bridge

	e.OnSessionStart(sessionStart(a))
	e.OnEvent(sdk.EventBeforeAgentStart, beforeAgentStart(a))
	e.OnEvent("agent_start", call(b.OnAgentStart))
	e.OnEvent("turn_start", call(b.OnTurnStart))
	e.OnEvent("session_before_compact", call(b.OnSessionBeforeCompact))
	e.OnEvent("session_before_tree", call(b.OnSessionBeforeTree))
	e.OnEvent("session_compact", sessionCompact(a))
	e.OnEvent("session_compact_failed", call(b.OnSessionCompactFailed))
	e.OnEvent("session_tree", call(b.OnSessionTree))
	e.OnEvent("session_shutdown", call(b.OnSessionShutdown))
	e.OnEvent("tool_call", toolCall())

	// crush-web-tools owns web_search and web_fetch; the calls Claude Code ran itself are answered over the bus.
	e.OnEvent(sdk.EventSessionStart, webAnswerer(b))

	if a.agentDir != "" {
		e.OnEvent(sdk.EventSessionStart, account(a))
	}

	e.OnEvent(sdk.EventSessionStart, settingsAnnouncer())
}

// host adapts one request's sdk.Context to bridge.Host. It is built fresh in every handler and stream call and never
// stored.
type host struct{ ctx sdk.Context }

// Notify drops the notice if the context is stale: a notice must never fail a turn.
func (h host) Notify(message, level string) {
	defer func() { _ = recover() }()

	h.ctx.Notify(message, level)
}

// SetStatus drops the status if the context is stale, as Notify does.
func (h host) SetStatus(key, text string) {
	defer func() { _ = recover() }()

	h.ctx.SetStatus(key, text)
}

// ClearStatus drops the call if the context is stale, as SetStatus does.
func (h host) ClearStatus(key string) {
	defer func() { _ = recover() }()

	h.ctx.ClearStatus(key)
}

// SessionID is the session's id.
func (h host) SessionID() (string, error) { return h.ctx.SessionManager().GetSessionID() }

// Publish emits data on the event bus channel.
func (h host) Publish(channel string, data any) error { return h.ctx.Events().Emit(channel, data) }

// Cwd is the session's working directory.
func (h host) Cwd() string { return h.ctx.Cwd() }

// AgentDir is "" outside a host, as in [newApp]; a call never fails on it.
func (h host) AgentDir() string {
	d, _ := sdk.AgentDir()

	return d
}

// ConfigDirName is "" outside a host, as AgentDir is.
func (h host) ConfigDirName() string {
	d, _ := sdk.ConfigDirName()

	return d
}

// SystemPrompt is the session's current system prompt.
func (h host) SystemPrompt() (string, error) { return h.ctx.GetSystemPrompt() }

// Mode is "" when the context is stale (the SDK panics), which no caller treats as the TUI.
func (h host) Mode() (mode string) {
	defer func() { _ = recover() }()

	return h.ctx.Mode()
}

// planCache detects each account profile's plan once, with `claude auth status` in that profile's directory.
type planCache struct {
	provider *config.ProviderConfig
	// startup is the plan detected at load, for the process's own directory.
	startup string

	mu    sync.Mutex // guards plans
	plans map[string]string
}

// newPlanCache returns the cache, or nil when provider.plan is configured: a configured plan wins for every profile.
func newPlanCache(p *config.ProviderConfig, configured bool) *planCache { //nolint:revive // reference shape
	if configured {
		return nil
	}

	c := &planCache{provider: p, plans: map[string]string{}}
	if p != nil && p.Plan != nil {
		c.startup = *p.Plan
	}

	return c
}

// forDir is the plan of the login in dir ("" for the process's own), and false when the cache is off.
func (c *planCache) forDir(dir string) (string, bool) {
	if c == nil {
		return "", false
	}

	if dir == "" {
		return c.startup, true
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if plan, ok := c.plans[dir]; ok {
		return plan, true
	}

	plan, _ := bridge.DetectPlanIn(context.Background(), c.provider, dir)
	c.plans[dir] = plan

	return plan, true
}

// ProviderID is the id of the provider the extension registers; it is also the provider of its models and the name of
// its API.
const ProviderID = "claude"

// providerName is the name PiG shows for the provider, in the model list, the help row and the sidebar.
const providerName = "Claude"

// provider is the claude-bridge provider.
func (a *app) provider() sdk.ProviderConfig {
	return sdk.ProviderConfig{
		"name": providerName, "baseUrl": ProviderID, "apiKey": "not-used", "api": ProviderID,
		"models": providerModels(a.config.Provider), "streamSimple": a.streamSimple,
	}
}

// providerModels is the model list registered with PiG.
func providerModels(p *config.ProviderConfig) []map[string]any {
	return modelpolicy.ApplyLongContext(modelpolicy.BuildModels(modelpolicy.Catalog()), bridge.LongContextSettings(p))
}

// streamSimple runs one model request through the bridge; a panic becomes a failed stream.
func (a *app) streamSimple(
	ctx sdk.Context, model, piContext, options map[string]any,
) (stream *sdk.ModelEventStream, err error) {
	defer func() {
		if r := recover(); r != nil {
			stream, err = nil, panicError{r}
		}
	}()

	return a.bridge.StreamSimple(requestContext(ctx), host{ctx}, model, piContext, options)
}

// requestContext is the Go context for one stream.
func requestContext(ctx sdk.Context) context.Context {
	if sig := ctx.Signal(); sig != nil {
		return sig
	}

	// Done() returns a different channel once the request completes and may be nil, so read it once up front.
	done := ctx.Done()
	if done == nil {
		return context.Background()
	}

	return doneContext{Context: context.Background(), done: done}
}

// doneContext is a context that ends when its done channel closes.
type doneContext struct {
	//nolint:containedctx // the context ends when the channel closes
	context.Context

	done <-chan struct{}
}

// Done returns the channel the context was built on.
func (c doneContext) Done() <-chan struct{} { return c.done }

// Err is [context.Canceled] once the done channel has closed, nil before.
func (c doneContext) Err() error {
	select {
	case <-c.done:
		return context.Canceled
	default:
		return nil
	}
}

// panicError turns a recovered panic at the provider boundary into a failed stream.
type panicError struct{ value any }

// Error is the panic value, prefixed.
func (p panicError) Error() string { return "claude-bridge: panic: " + fmt.Sprint(p.value) }

// Window lengths in seconds: Claude Code's session window is five hours and its other windows are seven days.
const (
	sessionSeconds = 5 * 60 * 60
	weeklySeconds  = 7 * 24 * 60 * 60
)

// PublishUsage publishes the plan's usage as the quota event of docs/ref/quota.md.
func (h host) PublishUsage(s bridge.UsageSnapshot) error {
	q, ok := quotaOf(s)
	if !ok {
		return nil
	}

	err := h.ctx.Events().Emit(QuotaChannel, q)
	if err != nil {
		return fmt.Errorf("publish %s: %w", QuotaChannel, err)
	}

	return nil
}

// quotaOf turns a usage snapshot into the quota of the claude-bridge provider: the limits of all models become windows
// and each model's limits become one entry of Models, in the order Claude Code gave them.
func quotaOf(s bridge.UsageSnapshot) (Quota, bool) {
	q := Quota{Provider: ProviderID, Plan: s.Plan, UpdatedAt: s.UpdatedAt}

	for _, limit := range s.Limits {
		w := Window{
			ID: limit.ID, Label: limit.Label, Used: limit.Utilization, ResetsAt: limit.ResetsAt,
			Seconds: windowSeconds(limit.Group),
		}

		if limit.Model == "" {
			q.Windows = append(q.Windows, w)

			continue
		}

		q.Models = appendModelWindow(q.Models, limit.Model, w)
	}

	return q, len(q.Windows) > 0
}

func appendModelWindow(models []ModelLimit, model string, w Window) []ModelLimit {
	for i := range models {
		if models[i].Model == model {
			models[i].Windows = append(models[i].Windows, w)

			return models
		}
	}

	return append(models, ModelLimit{Model: model, Windows: []Window{w}})
}

func windowSeconds(group string) int64 {
	switch group {
	case bridge.GroupSession:
		return sessionSeconds
	case bridge.GroupWeekly:
		return weeklySeconds
	default:
		return 0
	}
}

// Channels on the event bus. The crush extension relays the settings pages and the quota into the live file.
const (
	// QuotaChannel carries one provider's quota. The contract lives in docs/ref/quota.md.
	QuotaChannel = "pig-crush:quota"
)

// Quota is the payload of [QuotaChannel] as docs/ref/quota.md defines it, cut to the sections Claude Code gives: the
// plan, the windows and the windows of one model.
type Quota struct {
	// Provider is the provider id as PiG names it.
	Provider string `json:"provider"`
	// Plan is the plan name as Claude Code words it, such as "Max".
	Plan string `json:"plan,omitempty"`
	// UpdatedAt is when the figures were read, Unix seconds.
	UpdatedAt int64 `json:"updatedAt"`
	// Windows are the limits of all models, at least one.
	Windows []Window `json:"windows"`
	// Models are the limits of one model each.
	Models []ModelLimit `json:"models,omitempty"`
}

// Window is a rate limit. Used is a percent; ResetsAt is Unix seconds and Seconds its length, or 0 when unknown.
type Window struct {
	// ID identifies the window when supplied.
	ID string `json:"id,omitempty"`
	// Label names the window for display.
	Label string `json:"label"`
	// Used is the percentage of the window used.
	Used float64 `json:"used"`
	// ResetsAt is the reset time in Unix seconds, or zero when unknown.
	ResetsAt int64 `json:"resetsAt,omitempty"`
	// Seconds is the window length in seconds, or zero when unknown.
	Seconds int64 `json:"seconds,omitempty"`
}

// ModelLimit is what Claude Code says about one model.
type ModelLimit struct {
	// Model names the model.
	Model string `json:"model"`
	// Windows holds the limits that apply to this model.
	Windows []Window `json:"windows,omitempty"`
}

// Tab is the settings page's schema, [settingspage.Tab].
type Tab = settingspage.Tab

// TabGroup is a titled group of settings, [settingspage.Group].
type TabGroup = settingspage.Group

// TabField is one setting, [settingspage.Field].
type TabField = settingspage.Field

const (
	typeBool, typeString = "bool", "string"
	pageTitle            = "Claude Code"
	tabOrder             = 70 // after pig-crush's own tabs and the Pruning, Checkpoints and Agents pages
)

// settingsAnnouncer announces the page when a session starts and whenever it is asked for (the crush extension may
// subscribe after this one started). Without pig-crush nobody listens.
func settingsAnnouncer() sdk.EventFunc {
	var pages settingspage.Announcer

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		dir, _ := sdk.AgentDir()
		if dir == "" {
			return nil, nil
		}

		page := settingsPage(config.GlobalConfigPath(dir), config.ReadPath(dir))

		pages.Announce(ctx, page)

		return nil, nil
	}
}

// settingsPage is the page for the file at file; source is the file the account profiles are read from, which differs
// only while the reference's older file is in use.
func settingsPage(file, source string) Tab {
	tab := Tab{
		ID: "crush-provider-claude", Title: pageTitle, Order: tabOrder, File: file,
		Note: "Saved to " + file + ". Changes apply at the next session.",
		Groups: []TabGroup{
			{Title: "Plan and models", Fields: []TabField{
				{
					Key: "provider.plan", Label: "Plan", Type: typeString, Default: "",
					Help: "pro, max, ultra, team or enterprise. Empty asks `claude auth status`.",
				},
				{
					Key: "provider.longContextExtraUsage", Label: "Metered 1M context", Type: typeBool, Default: false,
					Help: "Offer the 1M context models that are billed as extra usage.",
				},
				{
					Key: "provider.fastMode", Label: "Fast mode at start", Type: typeBool, Default: false,
					Help: "Start every session with Claude Code's fast mode on; /claude fast toggles it.",
				},
				{
					Key: "provider.promptCacheTtl", Label: "Prompt cache TTL", Type: typeString, Default: "",
					Help: "1h or 5m. Empty lets Claude Code choose.",
				},
			}},
			{Title: "Tools and context", Fields: []TabField{
				{
					Key: "provider.webTools", Label: "Web search and fetch", Type: typeBool, Default: true,
					Help: "On Claude models, Claude Code runs web_search and web_fetch with its own WebSearch and " +
						"WebFetch; off, crush-web-tools runs them.",
				},
				{
					Key: "provider.strictMcpConfig", Label: "Strict MCP config", Type: typeBool, Default: true,
					Help: "Block MCP servers from ~/.claude.json and .mcp.json.",
				},
				{
					Key: "provider.autoMemoryEnabled", Label: "Auto memory", Type: typeBool, Default: false,
					Help: "Let Claude Code keep its own memory files.",
				},
			}},
		},
	}

	// Account profiles are defined by hand (a name and a Claude config directory each); the page picks the default.
	cfg, err := accounts.Load(source)
	if err == nil && len(cfg.Profiles) > 0 {
		group := TabGroup{Title: "Account", Fields: []TabField{{
			Key: "accounts.default", Label: "Default account", Type: typeString, Default: "",
			Help: "One of " + joinNames(cfg.Names()) + ". Workspaces choose their own with /claude account.",
		}}}

		tab.Groups = append([]TabGroup{group}, tab.Groups...)
	}

	return tab
}

func joinNames(names []string) string {
	return strings.Join(names, ", ")
}
