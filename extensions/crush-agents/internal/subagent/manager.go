package subagent

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/settings"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/worktree"
)

// Manager starts and controls runs.
type Manager struct {
	// Registry holds the runs.
	Registry *Registry

	// Settings and Catalog return the current configuration.
	Settings func() settings.Settings
	// Catalog returns the current modes.
	Catalog func() *mode.Catalog

	// Latest returns a live context of the parent session, for notifications after a tool call returned.
	Latest func() (sdk.Context, bool)

	// slots limits how many runs execute at once.
	slots chan struct{}
}

// NewManager wires a manager.
func NewManager(
	registry *Registry, s func() settings.Settings, c func() *mode.Catalog, latest func() (sdk.Context, bool),
) *Manager {
	limit := max(s().Subagents.MaxConcurrent, 1)

	return &Manager{
		Registry: registry,
		Settings: s,
		Catalog:  c,
		Latest:   latest,
		slots:    make(chan struct{}, limit),
	}
}

// defaultMode runs when the call names no subagent_type.
const (
	defaultMode       = "general"
	notificationLimit = 40000
	summaryWords      = 6
)

var (
	errParentUnavailable = errors.New("parent session unavailable")
	errNotificationPanic = errors.New("notification panic")
	errPromptRequired    = errors.New("prompt is required")
	errDepth             = errors.New("subagents cannot start subagents here")
	errUnknownType       = errors.New("unknown subagent_type")
	errNoSubagent        = errors.New("no subagent")
	errSubagent          = errors.New("subagent")
)

// Start begins a run, or resumes one, and returns it. depth is the caller's: 0 for the main session.
func (m *Manager) Start(ctx sdk.Context, req Request, depth int) (*Run, error) {
	if strings.TrimSpace(req.Prompt) == "" {
		return nil, errPromptRequired
	}

	cfg := m.Settings()
	if depth > cfg.Subagents.MaxDepth {
		return nil, fmt.Errorf("%w (maxDepth is %d)", errDepth, cfg.Subagents.MaxDepth)
	}

	if req.Resume != "" {
		return m.resume(req)
	}

	name := first(req.Mode, defaultMode)

	md, err := m.subagentMode(name)
	if err != nil {
		return nil, err
	}

	model, modelName, err := resolveModel(ctx, first(req.Model, md.Model))
	if err != nil {
		return nil, err
	}

	return m.startRun(ctx, req, depth, cfg, md, model, modelName)
}

// Steer sends a message into a running subagent.
func (m *Manager) Steer(id, message string) error {
	run, ok := m.Registry.Get(id)
	if !ok {
		return fmt.Errorf("%w %q", errNoSubagent, id)
	}

	run.mu.Lock()
	session, status := run.session, run.status
	run.mu.Unlock()

	if status != Running || session == nil {
		return fmt.Errorf("%w %s is %s; use agent with resume to continue a finished one", errSubagent, id, status)
	}

	return session.Steer(message)
}

// Stop aborts a running subagent.
func (m *Manager) Stop(id string) error {
	run, ok := m.Registry.Get(id)
	if !ok {
		return fmt.Errorf("%w %q", errNoSubagent, id)
	}

	return run.stop()
}

func (m *Manager) startRun(
	ctx sdk.Context, req Request, depth int, cfg settings.Settings, md mode.Mode, model any, modelName string,
) (*Run, error) {
	thinking := first(req.Thinking, md.Thinking)
	if thinking == "" {
		thinking, _ = ctx.GetThinkingLevel()
	}

	run := &Run{
		ID:          m.Registry.NewID(md.Name),
		Mode:        md.Name,
		Description: first(req.Description, summarize(req.Prompt)),
		Prompt:      req.Prompt,
		Model:       modelName,
		Thinking:    thinking,
		Depth:       depth + 1,
		Background:  pick(req.Background, md.Background, cfg.BackgroundByDefault()),
		Policy:      req.ParentPolicy.Intersect(cfg.Permission.Then(md.Permission)).Intersect(md.ToolPolicy),
		status:      Queued,
		maxTurns:    first0(md.MaxTurns, cfg.Subagents.DefaultMaxTurns),
		done:        make(chan struct{}),
	}

	cwd := ctx.Cwd()

	if cfg.WorktreesEnabled() && pick(req.Worktree, md.Worktree, cfg.Worktrees.Default) {
		wt, err := worktree.Create(RunContext(ctx), cwd, run.ID)
		if err != nil {
			return m.failStart(run, fmt.Errorf("worktree: %w", err))
		}

		run.Worktree, cwd = wt, wt.Dir
	}

	session, err := ctx.CreateAgentSession(m.sessionOptions(md, run, cwd, model, thinking))
	if err != nil {
		cleanupErr := m.discardWorktree(run)

		return m.failStart(run, fmt.Errorf("start subagent: %w", errors.Join(err, cleanupErr)))
	}

	err = m.bind(session, run)
	if err != nil {
		session.Dispose()

		cleanupErr := m.discardWorktree(run)

		return m.failStart(run, fmt.Errorf("start subagent: %w", errors.Join(err, cleanupErr)))
	}

	session.Subscribe(m.listener(run))
	m.Registry.add(run)

	go m.execute(run, req.Prompt)

	return run, nil
}

func (m *Manager) failStart(run *Run, err error) (*Run, error) {
	run.mu.Lock()
	run.status, run.err, run.ended = Failed, err, time.Now()
	run.undelivered = true
	close(run.done)
	run.mu.Unlock()
	m.Registry.add(run)
	m.notify(run)

	return nil, err
}

func (m *Manager) subagentMode(name string) (mode.Mode, error) {
	md, ok := m.Catalog().Get(name)
	if !ok || !md.Subagent() {
		return md, fmt.Errorf("%w %q; available: %s", errUnknownType, name, names(m.Catalog().Subagents()))
	}

	return md, nil
}

// sessionOptions are the child session's options: the mode's model, thinking, tools and prompt, and no subagent tools
// past the depth limit.
func (m *Manager) sessionOptions(
	md mode.Mode, run *Run, cwd string, model any, thinking string,
) sdk.CreateAgentSessionOptions {
	options := sdk.CreateAgentSessionOptions{
		Cwd:           cwd,
		Model:         model,
		ThinkingLevel: thinking,
		Tools:         md.Tools,
		ExcludeTools:  md.DisallowedTools,
	}

	if run.Depth > m.Settings().Subagents.MaxDepth {
		options.ExcludeTools = slices.Concat(options.ExcludeTools, ToolNames)
	}

	if md.Prompt != "" {
		if md.PromptMode == mode.PromptReplace {
			options.Resources.SystemPrompt = &md.Prompt
		} else {
			options.Resources.AppendSystemPrompt = []string{md.Prompt}
		}
	}

	return options
}

// bind writes the child's handoff, then starts the child's extensions, whose crush-agents instance reads it.
func (m *Manager) bind(session *sdk.AgentSession, run *Run) error {
	id, err := session.CurrentSessionID()
	if err != nil {
		return err
	}

	handoff := Handoff{RunID: run.ID, Mode: run.Mode, Depth: run.Depth, Policy: run.Policy}

	err = WriteHandoff(m.Registry.HandoffDir, id, handoff)
	if err != nil {
		return fmt.Errorf("handoff: %w", err)
	}

	run.session, run.sessionID = session, id

	file, err := session.CurrentSessionFile()
	if err == nil {
		run.sessionFile = file
	}

	m.Registry.bindChild(id, run)

	err = session.BindExtensions()
	if err != nil {
		RemoveHandoff(m.Registry.HandoffDir, id)

		return err
	}

	return nil
}

// resume requeues the finished run req.Resume to continue its session with req.Prompt.
func (m *Manager) resume(req Request) (*Run, error) {
	run, ok := m.Registry.Get(req.Resume)
	if !ok {
		return nil, fmt.Errorf("%w %q to resume; agent action=status lists them", errNoSubagent, req.Resume)
	}

	run.mu.Lock()

	if !run.status.Finished() || run.session == nil {
		status := run.status
		run.mu.Unlock()

		return nil, fmt.Errorf("%w %s is %s and cannot be resumed", errSubagent, run.ID, status)
	}

	run.status, run.result, run.err = Queued, "", nil
	run.turns, run.wrapUpSent, run.stopRequest, run.woken = 0, false, false, false
	run.started, run.ended = time.Time{}, time.Time{}
	run.done = make(chan struct{})

	if req.Background != nil {
		run.Background = *req.Background
	}

	run.mu.Unlock()

	m.Registry.changed()

	go m.execute(run, req.Prompt)

	return run, nil
}

// execute runs one prompt of a run to completion.
func (m *Manager) execute(run *Run, prompt string) {
	m.slots <- struct{}{}

	defer func() { <-m.slots }()

	session, start := run.begin()
	if !start {
		m.finish(run, nil)

		return
	}

	m.Registry.changed()

	err := session.Prompt(context.Background(), prompt)

	run.mu.Lock()
	run.prompting = false
	run.mu.Unlock()

	m.finish(run, err)
}

func (r *Run) begin() (*sdk.AgentSession, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.stopRequest {
		return nil, false
	}

	r.status, r.started, r.prompting = Running, time.Now(), true

	return r.session, true
}

// finish records the outcome of the run's latest turn and reports it.
func (m *Manager) finish(run *Run, err error) {
	result := ""

	state, stateErr := run.session.State()
	if stateErr == nil && state.LastAssistantText != nil {
		result = *state.LastAssistantText
	}

	if run.Worktree != nil {
		changes, inspectErr := worktree.Inspect(context.Background(), run.Worktree)
		if inspectErr == nil {
			result = strings.TrimSpace(result + "\n\n" + changes.Summary(run.Worktree))
		}
	}

	run.mu.Lock()
	run.ended, run.result, run.currentTool = time.Now(), result, ""

	switch {
	case run.stopRequest:
		run.status = Stopped
	case err != nil:
		run.status, run.err = Failed, err
	default:
		run.status = Done
	}

	background, done := run.Background || run.woken, run.done
	if background {
		run.undelivered = true
	}

	closeDone(done)

	run.mu.Unlock()

	m.Registry.changed()

	if background {
		m.notify(run)
	}

	m.Registry.prune(max(m.Settings().Subagents.KeepFinished, 1))
}

func closeDone(done chan struct{}) {
	select {
	case <-done:
	default:
		close(done)
	}
}

// listener follows the child's events for the panel, the turn limit, and wake-ups after the run ended.
func (m *Manager) listener(run *Run) sdk.AgentSessionEventListener {
	return func(event map[string]any) {
		kind := value.As[string](event["type"])

		run.mu.Lock()
		result := m.updateEvent(run, event, kind)

		session := run.session
		run.mu.Unlock()

		if result.steer && session != nil {
			_ = session.Steer("You have reached your turn limit. Stop now and reply with your report of what you did and found.")
		}

		if result.abort && session != nil {
			go func() { _ = session.Abort() }()
		}

		if result.settled {
			go m.finish(run, nil)
		}

		if result.changed || result.wokeUp {
			m.Registry.changed()
		}
	}
}

type eventResult struct {
	changed, steer, abort, wokeUp, settled bool
}

func (m *Manager) updateEvent(run *Run, event map[string]any, kind string) eventResult {
	result := eventResult{changed: true}

	switch kind {
	case "agent_start":
		// Something other than execute started a turn: a background task's notification woke the child.
		if !run.prompting && run.status.Finished() {
			run.status, run.woken, run.ended = Running, true, time.Time{}
			run.done = make(chan struct{})
			result.wokeUp = true
		}

	case "agent_end":
		result.settled = run.woken && !run.prompting && run.status == Running

	case "tool_execution_start":
		run.currentTool = value.As[string](event["toolName"])

	case "tool_execution_end":
		run.currentTool = ""

	case "message_end":
		run.tokens, run.output = usageOf(event, run.tokens, run.output)

	case "turn_end":
		result.steer, result.abort = m.turnEnd(run)

	default:
		result.changed = false
	}

	return result
}

func (m *Manager) turnEnd(run *Run) (steer, abort bool) {
	run.turns++
	if run.maxTurns <= 0 {
		return false, false
	}

	grace := max(m.Settings().Subagents.GraceTurns, 0)

	if run.turns >= run.maxTurns && !run.wrapUpSent {
		run.wrapUpSent, steer = true, true
	}

	if run.turns >= run.maxTurns+grace {
		run.stopRequest, abort = true, true
	}

	return steer, abort
}

// stop asks the run to stop and aborts its session; a finished run is left alone.
func (r *Run) stop() error {
	r.mu.Lock()

	session, status := r.session, r.status
	if !status.Finished() {
		r.stopRequest = true
	}

	r.mu.Unlock()

	if status.Finished() || session == nil {
		return nil
	}

	return session.Abort()
}

// notify tells the parent session a background run finished, with its report.
func (m *Manager) notify(run *Run) {
	defer func() {
		if recovered := recover(); recovered != nil {
			m.notificationFailed(run, fmt.Errorf("%w: %v", errNotificationPanic, recovered))
		}
	}()

	ctx, ok := m.Latest()
	if !ok {
		m.notificationFailed(run, errParentUnavailable)

		return
	}

	options := sdk.SendMessageOptions{DeliverAs: "followUp", TriggerTurn: sdk.Bool(true)}

	err := ctx.SendMessage("crush-agents", Report(run.Snapshot(), notificationLimit), true, options)
	if err != nil {
		m.notificationFailed(run, err)

		return
	}

	run.mu.Lock()
	run.undelivered = false
	run.notificationErr = nil
	run.mu.Unlock()
}

func (m *Manager) notificationFailed(run *Run, err error) {
	run.mu.Lock()
	run.notificationErr = err
	run.undelivered = true
	run.mu.Unlock()
	m.Registry.changed()
}

// discardWorktree removes the run's worktree, if it has one.
func (m *Manager) discardWorktree(run *Run) error {
	if run.Worktree != nil {
		return worktree.Remove(context.Background(), run.Worktree, true)
	}

	return nil
}

// names joins the modes' names with commas.
func names(modes []mode.Mode) string {
	out := make([]string, len(modes))

	for i, md := range modes {
		out[i] = md.Name
	}

	return strings.Join(out, ", ")
}

// summarize is the prompt's first six words, as a description.
func summarize(prompt string) string {
	words := strings.Fields(prompt)
	if len(words) > summaryWords {
		words = words[:summaryWords]
	}

	return strings.Join(words, " ")
}

// first is the first value not blank.
func first(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}

	return ""
}

// first0 is the first positive value, else 0.
func first0(values ...int) int {
	for _, v := range values {
		if v > 0 {
			return v
		}
	}

	return 0
}

// pick is the call's value, else the mode's, else fallback.
func pick(call, fromMode *bool, fallback bool) bool {
	switch {
	case call != nil:
		return *call
	case fromMode != nil:
		return *fromMode
	default:
		return fallback
	}
}

// RunContext is ctx's run context, or context.Background when ctx has none (outside a run Signal is nil, and a nil
// context panics in exec.CommandContext).
func RunContext(ctx sdk.Context) context.Context {
	c := ctx.Signal()
	if c != nil {
		return c
	}

	return context.Background()
}

// usageOf reads an assistant message_end event: the context size after the reply, and output plus what the reply wrote.
// Anything else leaves tokens and output as they were.
func usageOf(event map[string]any, tokens, output int) (contextTokens, outputTokens int) {
	message, ok := event["message"].(map[string]any)
	if !ok || value.As[string](message["role"]) != "assistant" {
		return tokens, output
	}

	usage, ok := message["usage"].(map[string]any)
	if !ok || usage == nil {
		return tokens, output
	}

	total := count(usage["totalTokens"])
	if total == 0 {
		total = count(usage["input"]) + count(usage["output"]) + count(usage["cacheRead"]) + count(usage["cacheWrite"])
	}

	return total, output + count(usage["output"])
}

// count is a JSON or Go number as an int; anything else is 0.
func count(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	default:
		return 0
	}
}
