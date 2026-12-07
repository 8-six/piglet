package crushcacheawareprune

import (
	"sync"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

const (
	typeBool, typeInt, typeList = "bool", "int", "list"
	groupPruning                = "Pruning"
	tabOrder                    = 40 // after pig-crush's own tabs

	maxCap        = 1_000_000
	capStep       = 25_000
	maxMinTokens  = 10_000
	maxMargin     = 20
	maxTurns      = 50
	maxHorizon    = 100
	minTokensStep = 50
)

// announcer announces the page when a session starts and whenever it is asked for (the crush extension may subscribe
// after this one started). Without pig-crush nobody listens.
func announcer(p *engine.State) func(sdk.Context) {
	var once sync.Once

	return func(ctx sdk.Context) {
		dir, _ := sdk.AgentDir()

		page, ok := settingsPageFor(p, dir)
		if !ok {
			return
		}

		if cwd := ctx.Cwd(); cwd != "" {
			page.Project = engine.ProjectPath(cwd)
		}

		once.Do(func() {
			_, _ = ctx.Events().On(SettingsRequest, func(ctx sdk.Context, _ any) error {
				return ctx.Events().Emit(SettingsChannel, page)
			})
		})

		_ = ctx.Events().Emit(SettingsChannel, page)
	}
}

// settingsPageFor is the /settings page for agentDir; ok is false without an agent directory.
func settingsPageFor(_ *engine.State, agentDir string) (Tab, bool) {
	if agentDir == "" {
		return Tab{}, false
	}

	return settingsPage(engine.GlobalPath(agentDir)), true
}

// settingsPage is the page for the global file at file; a project file still wins for the keys it sets.
func settingsPage(file string) Tab {
	d := engine.Defaults()

	return Tab{
		ID: "crush-cache-aware-prune", Title: "Pruning", Order: tabOrder, File: file,
		Note:   "Saved to " + file + ". Applies from the next request; the compress tool from the next session.",
		Groups: []TabGroup{pruningGroup(d), protectGroup(d), gateGroup(d), capGroup(d)},
	}
}

func pruningGroup(d engine.Settings) TabGroup {
	return TabGroup{Title: groupPruning, Fields: []TabField{
		{
			Key: "enabled", Label: "Pruning", Type: typeBool, Default: d.Enabled,
			Help: "Replace stale tool output with short placeholders. The context cap has its own switch.",
		},
		{
			Key: "strategies.dedupe", Label: "Repeated calls", Type: typeBool, Default: d.Strategies.Dedupe,
			Help: "Prune results repeated by a later identical call.",
		},
		{
			Key: "strategies.dedupeTools", Label: "Repeat tools", Type: typeList, Default: d.Strategies.DedupeTools,
			Help: "Tools whose identical calls count as duplicates.",
		},
		{
			Key: "strategies.superseded", Label: "Superseded reads", Type: typeBool, Default: d.Strategies.Superseded,
			Help: "Prune reads replaced by a later whole-file read or write.",
		},
		{
			Key: "strategies.errors", Label: "Failed calls", Type: typeBool, Default: d.Strategies.Errors,
			Help: "Prune the output of failed calls.",
		},
		{
			Key: "strategies.errorMinTurns", Label: "Failure age", Type: typeInt, Min: 1, Max: maxTurns,
			Default: d.Strategies.ErrorMinTurns, Help: "User turns a failure must be old before it is pruned.",
		},
	}}
}

func protectGroup(d engine.Settings) TabGroup {
	return TabGroup{Title: "Protect", Fields: []TabField{
		{
			Key: "protect.recentTurns", Label: "Recent turns", Type: typeInt, Min: 0, Max: maxTurns,
			Default: d.Protect.RecentTurns, Help: "Latest user turns that are never pruned.",
		},
		{
			Key: "protect.tools", Label: "Protected tools", Type: typeList, Default: d.Protect.Tools,
			Help: "Tools never pruned, added to the built-in list (edit, write, todo, ask, skill and others).",
		},
		{
			Key: "protect.paths", Label: "Protected paths", Type: typeList, Default: d.Protect.Paths,
			Help: "Globs of files whose reads are never pruned; * and ? stay in a segment, ** crosses.",
		},
		{
			Key: "protect.minTokens", Label: "Smallest result", Type: typeInt, Min: 0, Max: maxMinTokens, Step: minTokensStep,
			Default: d.Protect.MinTokens, Help: "Results below this many tokens are left alone.",
		},
	}}
}

func gateGroup(d engine.Settings) TabGroup {
	return TabGroup{Title: "Cache gate", Fields: []TabField{
		{
			Key: "gate.horizon", Label: "Horizon", Type: typeInt, Min: 1, Max: maxHorizon, Default: d.Gate.Horizon,
			Help: "Later requests the saving is counted over.",
		},
		{
			Key: "gate.margin", Label: "Margin", Type: typeInt, Min: 1, Max: maxMargin, Default: int(d.Gate.Margin),
			Help: "How many times the saving must exceed the cache rebuild.",
		},
		{
			Key: "gate.warmPrunes", Label: "Prune warm cache", Type: typeBool, Default: d.Gate.WarmPrunes,
			Help: "Allow prunes that pay off while the cache is warm. Off: only at free moments.",
		},
	}}
}

func capGroup(d engine.Settings) TabGroup {
	return TabGroup{Title: "Context cap and compress", Fields: []TabField{
		{
			Key: "contextCap.enabled", Label: "Context cap", Type: typeBool, Default: d.ContextCap.Enabled,
			Help: "Compact long-window models early, at the end of a run.",
		},
		{
			Key: "contextCap.maxTokens", Label: "Cap tokens", Type: typeInt, Min: engine.MinCap, Max: maxCap, Step: capStep,
			Default: d.ContextCap.MaxTokens, Help: "The context size that triggers the compaction.",
		},
		{
			Key: "compress.enabled", Label: "Compress tool", Type: typeBool, Default: d.Compress.Enabled,
			Help: "Offer the model a tool that replaces finished explorations with its own summary.",
		},
	}}
}
