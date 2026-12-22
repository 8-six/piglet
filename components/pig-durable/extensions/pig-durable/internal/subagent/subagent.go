// Package subagent runs modes as child sessions of the host (sdk.CreateAgentSession): queued under a concurrency cap,
// optionally in their own worktree, in the background or in the foreground, steerable, stoppable and resumable while
// their session is kept.
package subagent

import (
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
	"github.com/8-six/truffle/extensions/pig-durable/internal/settings"
)

// The glyphs this package draws, matching the frontend's style/glyphs.go: an extension cannot import the frontend, so
// it keeps its own copy of the tokens it uses.
const (
	glyphSeparator = "·" // between parts of one line
	glyphCurrent   = "→" // the tool running now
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

	// Record saves a run's state in the parent session, so it outlives the process; nil saves nothing.
	Record func(journal.Record)

	// slots limits how many runs execute at once.
	slots chan struct{}
}

// NewManager wires a manager.
func NewManager(
	registry *Registry, s func() settings.Settings, c func() *mode.Catalog, latest func() (sdk.Context, bool),
) *Manager {
	limit := max(s().Subagents.MaxConcurrent, 1)

	return &Manager{
		Registry: registry, Settings: s, Catalog: c, Latest: latest, slots: make(chan struct{}, limit),
	}
}

// defaultMode runs when the call names no subagent_type.
const (
	defaultMode       = "default"
	notificationLimit = 40000
	goalTool          = "goal"
	summaryWords      = 6
)
