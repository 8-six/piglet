package subagent

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
	"github.com/8-six/truffle/extensions/pig-durable/internal/settings"
	"github.com/8-six/truffle/extensions/pig-durable/internal/worktree"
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
		return m.resume(ctx, req)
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

// Promote moves every foreground subagent of the main session to the background, oldest first, and returns their IDs.
func (m *Manager) Promote() []string {
	var moved []string

	for _, snap := range m.Registry.Snapshots() {
		run, ok := m.Registry.Get(snap.ID)
		if ok && run.Depth == 1 && run.Promote() {
			moved = append(moved, run.ID)
		}
	}

	if len(moved) > 0 {
		m.Registry.changed()
	}

	return moved
}

// newSession creates the child session with its file among the subagent transcripts. Without an agent directory the
// file stays where the host puts sessions.
func newSession(ctx sdk.Context, options sdk.CreateAgentSessionOptions) (*sdk.AgentSession, error) {
	agentDir, err := sdk.AgentDir()
	if err == nil && agentDir != "" {
		dir := TranscriptDir(agentDir)

		transcript, createErr := sdk.SessionManagerCreate(ctx, options.Cwd, &dir, nil)
		if createErr != nil {
			return nil, fmt.Errorf("create transcript: %w", createErr)
		}

		options.SessionManager = &transcript
	}

	return ctx.CreateAgentSession(options) //nolint:wrapcheck // the caller says what failed
}

func (m *Manager) startRun(
	ctx sdk.Context, req Request, depth int, cfg settings.Settings, md mode.Mode, model any, modelName string,
) (*Run, error) {
	thinking := first(req.Thinking, md.Thinking)
	if thinking == "" {
		thinking, _ = ctx.GetThinkingLevel()
	}

	run := &Run{
		ID: m.Registry.NewID(md.Name), Mode: md.Name, Description: first(req.Description, summarize(req.Prompt)),
		Prompt: req.Prompt, Model: modelName, Thinking: thinking, Depth: depth + 1,
		Background: pick(req.Background, md.Background, cfg.BackgroundByDefault()),
		Policy:     req.ParentPolicy.Intersect(md.Permission).Intersect(md.ToolPolicy), status: Queued,
		maxTurns: first0(md.MaxTurns, cfg.Subagents.DefaultMaxTurns), done: make(chan struct{}),
		moved: make(chan struct{}),
	}

	cwd := ctx.Cwd()

	if cfg.WorktreesEnabled() && pick(req.Worktree, md.Worktree, cfg.Worktrees.Default) {
		wt, err := worktree.Create(RunContext(ctx), cwd, run.ID)
		if err != nil {
			return m.failStart(run, fmt.Errorf("worktree: %w", err))
		}

		run.Worktree, cwd = wt, wt.Dir
	}

	session, err := newSession(ctx, m.sessionOptions(ctx, md, run, cwd, model, thinking))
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
	m.record(run)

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

// extensionPath names pig-agents for a child session: its source path when the host knows it, else its fused member
// name, which is how a Piglet Binary carries the extension.
func extensionPath(ctx sdk.Context) string {
	if info, ok := ctx.ExtensionSourceInfo(); ok {
		p := info.Path
		if strings.HasPrefix(p, "builtin:") || strings.ContainsAny(p, `/\`) {
			return p
		}
	}

	return "builtin:pig-durable"
}

// sessionOptions are the child session's options: the mode's model, thinking, tools and prompt, and no subagent tools
// past the depth limit. The child loads pig-durable itself so its handoff permission gate runs in the child session;
// a fused Piglet Binary loads no member by default.
func (m *Manager) sessionOptions(
	ctx sdk.Context, md mode.Mode, run *Run, cwd string, model any, thinking string,
) sdk.CreateAgentSessionOptions {
	options := sdk.CreateAgentSessionOptions{
		Cwd: cwd, Model: model, ThinkingLevel: thinking, Tools: md.Tools,
		// The session's goal is the main agent's: a subagent gets no goal tool.
		ExcludeTools: slices.Concat(md.DisallowedTools, []string{goalTool}),
		Resources:    sdk.ResourceOptions{AdditionalExtensionPaths: []string{extensionPath(ctx)}},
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

// bind writes the child's handoff, then starts the child's extensions, whose pig-agents instance reads it.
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

// resume requeues the finished run req.Resume to continue its session with req.Prompt. A run restored from the journal
// has no open session yet; it is opened from its transcript first.
func (m *Manager) resume(ctx sdk.Context, req Request) (*Run, error) {
	run, ok := m.Registry.Get(req.Resume)
	if !ok {
		return nil, fmt.Errorf("%w %q to resume; agent action=status lists them", errNoSubagent, req.Resume)
	}

	run.mu.Lock()

	if !run.status.Finished() || (run.session == nil && run.sessionFile == "") {
		status := run.status
		run.mu.Unlock()

		return nil, fmt.Errorf("%w %s is %s and cannot be resumed", errSubagent, run.ID, status)
	}

	previous, previousErr, closed := run.status, run.err, run.session == nil
	previousResult := run.result
	run.status, run.result, run.err = Queued, "", nil
	run.turns, run.wrapUpSent, run.stopRequest, run.woken = 0, false, false, false
	run.started, run.ended = time.Time{}, time.Time{}
	run.done, run.moved = make(chan struct{}), make(chan struct{})

	if req.Background != nil {
		run.Background = *req.Background
	}

	run.mu.Unlock()

	if closed {
		err := m.reopen(ctx, run, req.ParentPolicy)
		if err != nil {
			run.mu.Lock()
			run.status, run.result, run.err = previous, previousResult, previousErr
			closeDone(run.done)
			run.mu.Unlock()

			return nil, fmt.Errorf("resume %s: %w", run.ID, err)
		}
	}

	m.record(run)
	m.Registry.changed()

	go m.execute(run, req.Prompt)

	return run, nil
}
