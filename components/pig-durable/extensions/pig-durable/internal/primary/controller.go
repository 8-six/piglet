// Package primary switches the main session between primary modes: model, thinking level, active tools, system prompt
// and permission rules follow the selected mode.
package primary

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/glob"
	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
)

// StatusKey is the footer status entry.
const StatusKey = "pig-agents"

// Default is the name that leaves primary modes and restores the session's own configuration.
const Default = "default"

// baseline is the session's own configuration, restored for what a mode does not set.
type baseline struct {
	// model is the session's model before any mode.
	model    string
	thinking string
	tools    []string
}

// Controller tracks the active primary mode.
type Controller struct {
	// mu guards the fields below.
	mu sync.Mutex
	// current is the active mode, when active.
	current mode.Mode
	active  bool
	// base is the session's own configuration, captured at the first switch.
	base *baseline

	// setModel, setThinking and setTools record what the active mode changed, so switching away restores it.
	setModel    bool
	setThinking bool
	setTools    bool
}

// Current returns the active mode, if any.
func (c *Controller) Current() (mode.Mode, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.current, c.active
}

// CurrentName is the active mode's name, or Default.
func (c *Controller) CurrentName() string {
	if m, ok := c.Current(); ok {
		return m.Name
	}

	return Default
}

var (
	errSubagentMode     = errors.New("is a subagent mode")
	errModelUnavailable = errors.New("is not available")
)

// Switch makes m the main session's mode.
func (c *Controller) Switch(ctx sdk.Context, m mode.Mode) error {
	if !m.Primary() {
		return fmt.Errorf("%s %w (mode: %s)", m.Name, errSubagentMode, m.Role)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.captureBaseline(ctx)

	switch {
	case m.Model != "":
		ok, err := ctx.SetModelNamed(m.Model)
		if err != nil || !ok {
			return fmt.Errorf("model %q of mode %s %w", m.Model, m.Name, errModelUnavailable)
		}

		c.setModel = true
	case c.setModel:
		c.restoreModel(ctx)
	default:
	}

	switch {
	case m.Thinking != "":
		ctx.SetThinkingLevel(m.Thinking)

		c.setThinking = true
	case c.setThinking:
		c.restoreThinking(ctx)
	default:
	}

	err := c.switchTools(ctx, m)
	if err != nil {
		return err
	}

	c.current, c.active = m, true
	ctx.SetStatus(StatusKey, "mode: "+m.Name)

	return nil
}

// Reset leaves the active mode and restores what it changed.
func (c *Controller) Reset(ctx sdk.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.base != nil {
		if c.setModel {
			c.restoreModel(ctx)
		}

		if c.setThinking {
			c.restoreThinking(ctx)
		}

		if c.setTools {
			c.restoreTools(ctx)
		}
	}

	c.current, c.active = mode.Mode{}, false

	ctx.ClearStatus(StatusKey)
}

// SystemPrompt returns the before_agent_start system prompt for the active mode, or "" to leave it.
func (c *Controller) SystemPrompt(base string) string {
	m, ok := c.Current()
	if !ok || m.Prompt == "" {
		return ""
	}

	if m.PromptMode == mode.PromptReplace || base == "" {
		return m.Prompt
	}

	return base + "\n\n" + m.Prompt
}

// SelectTools returns the tools a mode gets: those of all matching its allow globs (or the session's base tools when it
// has none), minus those matching its deny globs.
func SelectTools(all, base, allow, deny []string) []string {
	opts := glob.Options{Dot: true, NoCase: true}

	candidates := base

	if allow != nil {
		candidates = nil

		for _, name := range all {
			if glob.MatchAny(allow, name, opts) {
				candidates = append(candidates, name)
			}
		}
	}

	out := []string{}

	for _, name := range candidates {
		if !glob.MatchAny(deny, name, opts) {
			out = append(out, name)
		}
	}

	return out
}

// Plan is the read-only planning mode. The cycle puts it right after Default, so one key press toggles into it.
const Plan = "plan"

// Cycle returns the name after current in the order Default, Plan when it exists, then each other primary mode,
// wrapping around.
func Cycle(primaries []mode.Mode, current string) string {
	order := make([]string, 1, 1+len(primaries))
	order[0] = Default

	if i := slices.IndexFunc(primaries, func(m mode.Mode) bool { return mode.Key(m.Name) == Plan }); i >= 0 {
		order = append(order, primaries[i].Name)
	}

	for _, m := range primaries {
		if key := mode.Key(m.Name); key != Plan && key != Default {
			order = append(order, m.Name)
		}
	}

	for i, name := range order {
		if mode.Key(name) == mode.Key(current) {
			return order[(i+1)%len(order)]
		}
	}

	return order[0]
}

func (c *Controller) switchTools(ctx sdk.Context, m mode.Mode) error {
	switch {
	case m.Tools != nil || len(m.DisallowedTools) > 0:
		all, err := ctx.GetAllTools()
		if err != nil {
			return err
		}

		names := make([]string, len(all))

		for i, t := range all {
			names[i] = t.Name
		}

		ctx.SetActiveTools(SelectTools(names, c.base.tools, m.Tools, m.DisallowedTools))
		c.setTools = true
	case c.setTools:
		c.restoreTools(ctx)
	default:
	}

	return nil
}

// captureBaseline records the session's configuration once, before the first mode changes it.
func (c *Controller) captureBaseline(ctx sdk.Context) {
	if c.base != nil {
		return
	}

	b := &baseline{model: ctx.ModelQualified()}
	b.thinking, _ = ctx.GetThinkingLevel()
	b.tools, _ = ctx.GetActiveTools()
	c.base = b
}

func (c *Controller) restoreModel(ctx sdk.Context) {
	if c.base.model != "" {
		_, _ = ctx.SetModelNamed(c.base.model) // an unknown model keeps the current one
	}

	c.setModel = false
}

func (c *Controller) restoreThinking(ctx sdk.Context) {
	if c.base.thinking != "" {
		ctx.SetThinkingLevel(c.base.thinking)
	}

	c.setThinking = false
}

func (c *Controller) restoreTools(ctx sdk.Context) {
	ctx.SetActiveTools(c.base.tools)
	c.setTools = false
}
