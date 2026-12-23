package goal

import (
	"errors"
	"sync"
)

// Names of what pig-goal puts into PiG.
const (
	// EntryType is the custom session entry that stores the goal state.
	EntryType = "pig-goal"
	// CommandName is the slash command.
	CommandName = "goal"
	// ToolName is the goal tool the model calls to complete, block or inspect the goal.
	ToolName = "goal"
	// WidgetKey is the pill above the editor while a goal is active.
	WidgetKey = "pig-goal"
	// MaxText is the default character limit of a goal objective.
	MaxText = 4000
	// MaxTurns is the default continuation turn budget of a goal.
	MaxTurns = 20
	// MaxTokens is the default token budget of a goal.
	MaxTokens = 200000
)

// Statuses of a goal.
const (
	statusActive  = "active"
	statusPaused  = "paused"
	statusDone    = "completed"
	statusCleared = "cleared"
	statusBudget  = "budget-exhausted"
)

// Actions of the goal tool.
const (
	actionComplete = "complete"
	actionBlocked  = "blocked"
	actionStatus   = "status"
)

// Stop reasons of a goal.
const (
	stopCompleted = "completed"
	stopBlocked   = "blocked"
	stopBudget    = "budget"
	stopPaused    = "paused"
	stopCleared   = "cleared"
	stopAborted   = "aborted"
	stopError     = "error"
)

// Commands of /goal.
const (
	commandOpen   = "open"
	commandSet    = "set"
	commandEdit   = "edit"
	commandPause  = "pause"
	commandResume = "resume"
	commandClear  = "clear"
	commandDone   = "done"
)

// Errors shown to the user and the model.
var (
	errEmptyText   = errors.New("goal text is empty")
	errTooLong     = errors.New("goal text is too long")
	errNoGoal      = errors.New("no goal set")
	errCompleted   = errors.New("goal is already completed")
	errUsage       = errors.New("/goal takes an objective, or edit <objective>, pause, resume, clear or done")
	errNoObjective = errors.New("/goal edit needs the new objective")
	errAction      = errors.New("unknown goal action; use complete, blocked or status")
)

// State is the goal and its usage, as the pig-goal custom session entry stores it.
type State struct {
	// Text is the objective, at most the configured maxText characters.
	Text string `json:"text"`
	// Status is active, paused, completed, cleared or budget-exhausted.
	Status string `json:"status"`
	// Turns counts the continuation turns injected so far.
	Turns int `json:"turns"`
	// MaxTurns is the turn budget.
	MaxTurns int `json:"maxTurns"`
	// Tokens counts the assistant usage since the goal started or was edited while active.
	Tokens int `json:"tokens"`
	// MaxTokens is the token budget.
	MaxTokens int `json:"maxTokens"`
	// CreatedAt and UpdatedAt are Unix seconds.
	CreatedAt  int64  `json:"createdAt"`
	UpdatedAt  int64  `json:"updatedAt"`
	StopReason string `json:"stopReason,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// app is the session's goal state machine. A handler may run while another reads it, so every field goes through mu.
type app struct {
	mu      sync.Mutex // guards every field below
	state   State
	running bool   // an agent run is active
	pending bool   // a goal message was sent and the run it starts has not begun yet
	failure string // stop reason found at agent_end for the run that is settling
}
