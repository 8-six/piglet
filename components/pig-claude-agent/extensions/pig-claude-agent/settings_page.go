package pigclaudeagent

import (
	"strings"

	"github.com/8-six/truffle/extensions/pig-kit/settingspage"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/accounts"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
)

// Tab is the settings page's schema, [settingspage.Tab].
type Tab = settingspage.Tab

// TabGroup is a titled group of settings, [settingspage.Group].
type TabGroup = settingspage.Group

// TabField is one setting, [settingspage.Field].
type TabField = settingspage.Field

const (
	typeBool, typeString = "bool", "string"
	pageTitle            = "Claude Code"
	tabOrder             = 70 // after truffle's own tabs and the Pruning and Agents pages
)

// settingsAnnouncer announces the page when a session starts and whenever it is asked for (truffle-core may
// subscribe after this one started). Without truffle nobody listens.
func settingsAnnouncer() sdk.EventFunc {
	var pages settingspage.Announcer

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		dir, _ := sdk.AgentDir()
		if dir == "" {
			return nil, nil
		}

		page := settingsPage(config.GlobalConfigPath(dir), config.ReadPath(dir))

		pages.Announce(ctx, page)

		return nil, nil
	}
}

// settingsPage is the page for the file at file; source is the file the account profiles are read from, which differs
// only while the reference's older file is in use.
func settingsPage(file, source string) Tab {
	tab := Tab{
		ID: "pig-claude-agent", Title: pageTitle, Order: tabOrder, File: file,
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
					Help: "Start every session with Claude Code's fast mode on; /claude fast toggles it.",
				},
				{
					Key: "provider.promptCacheTtl", Label: "Prompt cache TTL", Type: typeString, Default: "",
					Help: "1h or 5m. Empty lets Claude Code choose.",
				},
			}},
			{Title: "Tools and context", Fields: []TabField{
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
	cfg, err := accounts.Load(source)
	if err == nil && len(cfg.Profiles) > 0 {
		group := TabGroup{Title: "Account", Fields: []TabField{{
			Key: "accounts.default", Label: "Default account", Type: typeString, Default: "",
			Help: "One of " + joinNames(cfg.Names()) + ". Workspaces choose their own with /claude account.",
		}}}

		tab.Groups = append([]TabGroup{group}, tab.Groups...)
	}

	return tab
}

func joinNames(names []string) string {
	return strings.Join(names, ", ")
}
