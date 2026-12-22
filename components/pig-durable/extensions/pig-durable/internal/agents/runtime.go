package agents

import (
	"errors"
	"os"
	"strconv"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
	"github.com/8-six/truffle/extensions/pig-durable/internal/mention"
	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
	"github.com/8-six/truffle/extensions/pig-durable/internal/permission"
	"github.com/8-six/truffle/extensions/pig-durable/internal/primary"
	"github.com/8-six/truffle/extensions/pig-durable/internal/settings"
	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
)

// agents is the extension's state: settings, modes, the primary mode, subagent runs, skills and permission grants.
type agents struct {
	mu       sync.Mutex // guards settings, catalog, latest, loadErr, handoffs, skills, grants, permission cache and last
	settings settings.Settings
	catalog  *mode.Catalog
	latest   *sdk.Context // the main session's latest context; nil before the first event
	loadErr  error        // the last settings or mode file problem, reported once
	handoffs map[string]*subagent.Handoff
	skills   []mention.Skill
	grants   map[string]map[string]bool // the subjects the user allowed for the rest of a session, by session ID
	last     []byte                     // the last report published

	// perm, permErr and permStamp cache permissions.json until its modification time or size changes.
	perm      permission.Config
	permErr   error
	permStamp string

	gate     *journal.Gate
	primary  primary.Controller
	registry *subagent.Registry
	manager  *subagent.Manager
}

// newAgents loads the settings and modes for the working directory and builds the subagent machinery.
func newAgents() *agents {
	dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults

	a := &agents{
		registry: subagent.NewRegistry(subagent.HandoffDir(dir)), handoffs: map[string]*subagent.Handoff{},
	}

	cwd, _ := os.Getwd()
	a.load(cwd)

	a.manager = subagent.NewManager(a.registry, a.settingsNow, a.catalogNow, a.context)
	a.registry.OnChange = a.publish

	return a
}

// load reads the settings and mode files for cwd.
func (a *agents) load(cwd string) {
	dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults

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

// baseConfig reads permissions.json again only when the file's modification time or size changed. fresh reports a
// reload, so a broken file is reported once per change.
func (a *agents) baseConfig() (cfg permission.Config, fresh bool, err error) {
	dir, _ := sdk.AgentDir()
	if dir == "" {
		return permission.Config{}, false, nil
	}

	path := permission.Path(dir)
	stamp := "missing"

	info, statErr := os.Stat(path)
	if statErr == nil {
		stamp = info.ModTime().String() + "/" + strconv.FormatInt(info.Size(), 10)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if stamp == a.permStamp {
		return a.perm, false, a.permErr
	}

	a.perm, a.permErr = permission.Load(path)
	a.permStamp = stamp

	return a.perm, true, a.permErr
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

// childOf returns the handoff of the session ctx belongs to when it is a pig-agents subagent, else nil.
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
