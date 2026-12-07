package crushagents

import (
	"context"
	"errors"
	"os"
	"sync"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mention"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/primary"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/settings"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

// agents is the extension's state: settings, modes, the primary mode, subagent runs, skills and permission grants. It
// is safe for concurrent use.
type agents struct {
	mu       sync.Mutex // guards settings, catalog, latest, loadErr, handoffs, skills, grants and last
	settings settings.Settings
	catalog  *mode.Catalog
	latest   *sdk.Context // the main session's latest context; nil before the first event
	loadErr  error        // the last settings or mode file problem, reported once
	handoffs map[string]*subagent.Handoff
	skills   []mention.Skill
	grants   map[string]map[string]bool // the rules the user allowed for the rest of a session, by session ID
	last     []byte                     // the last report published

	primary  primary.Controller
	registry *subagent.Registry
	manager  *subagent.Manager
}

// newAgents loads the settings and modes for the working directory and builds the subagent machinery.
func newAgents() *agents {
	dir, _ := sdk.AgentDir()

	a := &agents{
		registry: subagent.NewRegistry(subagent.HandoffDir(dir)),
		handoffs: map[string]*subagent.Handoff{},
	}

	cwd, _ := os.Getwd()
	a.load(cwd)

	a.manager = subagent.NewManager(a.registry, a.settingsNow, a.catalogNow, a.context)
	a.registry.OnChange = a.publish

	return a
}

// load reads the settings and mode files for cwd.
func (a *agents) load(cwd string) {
	dir, _ := sdk.AgentDir()

	s, settingsErr := settings.Load(settings.Paths(dir, cwd)...)
	c, modesErr := mode.Load(mode.Dirs(dir, cwd)...)

	a.mu.Lock()
	defer a.mu.Unlock()

	a.settings, a.catalog = s, c
	a.loadErr = errors.Join(settingsErr, modesErr)
}

// takeLoadErr returns the last load problem and clears it, so it is reported once.
func (a *agents) takeLoadErr() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	err := a.loadErr
	a.loadErr = nil

	return err
}

func (a *agents) settingsNow() settings.Settings {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.settings
}

func (a *agents) catalogNow() *mode.Catalog {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.catalog
}

// touch remembers the latest context of the main session, for work that outlives a handler.
func (a *agents) touch(ctx sdk.Context) {
	if a.childOf(ctx) != nil {
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.latest = &ctx
}

// context is the main session's latest context, and false before there is one.
func (a *agents) context() (sdk.Context, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.latest == nil {
		return sdk.Context{}, false
	}

	return *a.latest, true
}

// childOf returns the handoff of the session ctx belongs to when it is a crush-agents subagent, else nil.
//
// A child session has its own instance of this extension, which finds its handoff file. The registry is checked first
// in case a host routes a child's events to the parent's instance.
func (a *agents) childOf(ctx sdk.Context) *subagent.Handoff {
	id, err := ctx.GetSessionID()
	if err != nil || id == "" {
		return nil
	}

	if run, ok := a.registry.Child(id); ok {
		return &subagent.Handoff{RunID: run.ID, Mode: run.Mode, Depth: run.Depth, Policy: run.Policy}
	}

	a.mu.Lock()
	cached, known := a.handoffs[id]
	a.mu.Unlock()

	if known {
		return cached
	}

	h, ok, err := subagent.ReadHandoff(a.registry.HandoffDir, id)

	var found *subagent.Handoff

	switch {
	case err != nil:
		// An unreadable handoff must not open the child up: deny everything it tries.
		found = &subagent.Handoff{RunID: "unknown", Policy: denyAll()}
	case ok:
		found = &h
	default:
	}

	a.mu.Lock()
	a.handoffs[id] = found
	a.mu.Unlock()

	return found
}

// depth is 0 in the main session and the run's depth in a subagent.
func (a *agents) depth(ctx sdk.Context) int {
	child := a.childOf(ctx)
	if child != nil {
		return child.Depth
	}

	return 0
}

// runContext is the run's cancellation context, or context.Background outside a run: ctx.Signal is nil there (commands,
// session start), and a nil context panics in exec.CommandContext and context.WithTimeout.
func runContext(ctx sdk.Context) context.Context {
	c := ctx.Signal()
	if c != nil {
		return c
	}

	return context.Background()
}
