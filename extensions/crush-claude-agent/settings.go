package crushclaudeagent

import (
	"strings"
	"sync"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-claude-agent/internal/accounts"
	"github.com/8-six/pig-crush/extensions/crush-claude-agent/internal/config"
)

const (
	typeBool, typeString = "bool", "string"
	pageTitle            = "Claude Code"
	tabOrder             = 70 // after pig-crush's own tabs and the Pruning, Checkpoints and Agents pages
)

// settingsAnnouncer announces the page when a session starts and whenever it is asked for (the crush extension may
// subscribe after this one started). Without pig-crush nobody listens.
func settingsAnnouncer() sdk.EventFunc {
	var once sync.Once

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		dir, _ := sdk.AgentDir()
		if dir == "" {
			return nil, nil
		}

		page := settingsPage(config.GlobalConfigPath(dir), config.ReadPath(dir))

		once.Do(func() {
			_, _ = ctx.Events().On(SettingsRequest, func(ctx sdk.Context, _ any) error {
				return ctx.Events().Emit(SettingsChannel, page)
			})
		})

		_ = ctx.Events().Emit(SettingsChannel, page)

		return nil, nil
	}
}

// settingsPage is the page for the file at file; source is the file the account profiles are read from, which differs
// only while the reference's older file is in use. It lists the provider settings a person changes; the rest of the
// file is left as it is. The frontend has no choice field, so the plan and the cache lifetime are text with their
// values in the help.
func settingsPage(file, source string) Tab {
	tab := Tab{
		ID: "crush-claude-agent", Title: pageTitle, Order: tabOrder, File: file,
		Note: "Saved to " + file + ". Changes apply at the next session.",
		Groups: []TabGroup{
			{Title: "Plan and models", Fields: []TabField{
				{
					Key: "provider.plan", Label: "Plan", Type: typeString, Default: "",
					Help: "pro, max, ultra, team or enterprise. Empty asks `claude auth status`.",
				},
				{
					Key: "provider.longContextExtraUsage", Label: "Metered 1M context", Type: typeBool, Default: false,
					Help: "Offer the 1M context models that are billed as extra usage.",
				},
				{
					Key: "provider.fastMode", Label: "Fast mode at start", Type: typeBool, Default: false,
					Help: "Start every session with Claude Code's fast mode on; /claude-fast toggles it.",
				},
				{
					Key: "provider.promptCacheTtl", Label: "Prompt cache TTL", Type: typeString, Default: "",
					Help: "1h or 5m. Empty lets Claude Code choose.",
				},
			}},
			{Title: "Tools and context", Fields: []TabField{
				{
					Key: "provider.webTools", Label: "Web search and fetch", Type: typeBool, Default: true,
					Help: "On Claude models, Claude Code runs web_search and web_fetch with its own WebSearch and WebFetch; off, crush-web-tools runs them.",
				},
				{
					Key: "provider.strictMcpConfig", Label: "Strict MCP config", Type: typeBool, Default: true,
					Help: "Block MCP servers from ~/.claude.json and .mcp.json.",
				},
				{
					Key: "provider.autoMemoryEnabled", Label: "Auto memory", Type: typeBool, Default: false,
					Help: "Let Claude Code keep its own memory files.",
				},
			}},
		},
	}

	// Account profiles are defined by hand (a name and a Claude config directory each); the page picks the default.
	if cfg, err := accounts.Load(source); err == nil && len(cfg.Profiles) > 0 {
		group := TabGroup{Title: "Account", Fields: []TabField{{
			Key: "accounts.default", Label: "Default account", Type: typeString, Default: "",
			Help: "One of " + joinNames(cfg.Names()) + ". Workspaces choose their own with /account.",
		}}}

		tab.Groups = append([]TabGroup{group}, tab.Groups...)
	}

	return tab
}

func joinNames(names []string) string {
	return strings.Join(names, ", ")
}
