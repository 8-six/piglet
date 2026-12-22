// Package settings reads truffle's own settings file, <agentDir>/truffle/settings.json.
package settings

// Defaults of the rows and times a setting leaves unset.
const (
	DefaultToolLines     = 10 // Crush's responseContextHeight
	DefaultThinkingLines = 10
	DefaultToastSeconds  = 3 // auto-dismiss 3s

	maxLines   = 200
	maxSeconds = 600
)

// Choices of ToolBlocks and ContextGrid.
const (
	BlocksCompact = "compact"
	BlocksFull    = "full"
	GridBlocks    = "blocks"
	GridCompact   = "compact"
	GridOff       = "off"
)
