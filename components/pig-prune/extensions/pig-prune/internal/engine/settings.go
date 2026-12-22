package engine

import (
	"slices"
)

// Settings files: the global <agent dir>/pig-prune/prune.json, which the /settings page edits, and the project file
// <workspace>/.pi/pig-prune.json, whose keys win.
const (
	globalFile  = "prune.json"
	projectFile = "pig-prune.json"

	defaultErrorTurns = 4
	defaultMinTokens  = 200
	defaultHorizon    = 10
	defaultMargin     = 2
	maxCap            = 1_000_000
	maxMinTokens      = 10_000
	maxHorizon        = 100
	maxMargin         = 20
	maxTurns          = 50
)

// Settings is the merged configuration. Decoding a file into Defaults() overwrites only the keys it sets.
type Settings struct {
	Enabled    bool       `json:"enabled"`
	Strategies strategies `json:"strategies"`
	Protect    protect    `json:"protect"`
	Gate       gate       `json:"gate"`
	ContextCap contextCap `json:"contextCap"`
	Compress   compress   `json:"compress"`
	Recall     recall     `json:"recall"`
}

type strategies struct {
	Dedupe        bool     `json:"dedupe"`
	DedupeTools   []string `json:"dedupeTools"`
	Superseded    bool     `json:"superseded"`
	Errors        bool     `json:"errors"`
	ErrorMinTurns int      `json:"errorMinTurns"` // user turns a failure must be old
}

type protect struct {
	RecentTurns int      `json:"recentTurns"`
	Tools       []string `json:"tools"` // added to protectedTools, not replacing them
	Paths       []string `json:"paths"` // globs of files whose reads are never pruned
	MinTokens   int      `json:"minTokens"`
}

type gate struct {
	Horizon    int     `json:"horizon"`
	Margin     float64 `json:"margin"`
	WarmPrunes bool    `json:"warmPrunes"`
}

type contextCap struct {
	Enabled bool `json:"enabled"`
	// MaxTokens is an explicit cap; zero derives the cap from the model's window and PiG's compaction reserve.
	MaxTokens int `json:"maxTokens"`
}

type compress struct {
	Enabled bool `json:"enabled"` // registers the tool; takes effect at the next session
}

type recall struct {
	Enabled bool `json:"enabled"` // registers the tool; takes effect at the next session
}

// Defaults is the built-in configuration.
func Defaults() Settings {
	return Settings{
		Enabled: true,
		Strategies: strategies{
			Dedupe: true, DedupeTools: []string{"find", "grep", "ls", "read"}, Superseded: true, Errors: true,
			ErrorMinTurns: defaultErrorTurns,
		},
		Protect: protect{
			RecentTurns: defaultErrorTurns, Tools: []string{}, Paths: []string{}, MinTokens: defaultMinTokens,
		},
		Gate:       gate{Horizon: defaultHorizon, Margin: defaultMargin, WarmPrunes: true},
		ContextCap: contextCap{Enabled: true},
		Recall:     recall{Enabled: true},
	}
}

func (s Settings) protectedTools() map[string]bool {
	tools := map[string]bool{}

	for _, name := range slices.Concat(protectedTools, s.Protect.Tools) {
		tools[name] = true
	}

	return tools
}
