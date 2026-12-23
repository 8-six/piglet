package pigclaudeagent

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/appdir"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/accounts"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/bridge"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/ccproto"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/config"
)

// app is the extension's state: the bridge, the loaded configuration and the plan of each account.
type app struct {
	// bridge runs Claude Code queries and handles session events.
	bridge *bridge.Bridge
	// config is claude.json as loaded at start.
	config config.Config
	// agentDir is "" outside a host (validate-only installs, tests).
	agentDir string
	// plans is nil when provider.plan is configured.
	plans *planCache
	// usable reports that Claude Code is installed and logged in, so its models can be offered.
	usable bool
	// login is the check that is still to run, nil when the answer was known at start.
	login *loginCheck

	mu      sync.Mutex // guards account
	account string     // the session's account profile, "" for the default login
}

// newApp loads the configuration, finds the plan and builds the bridge.
func newApp() *app {
	agentDir, _ := sdk.AgentDir()
	configDirName, _ := sdk.ConfigDirName()
	cfg := config.Load(agentDir)

	// Known before the provider registers, since the plan decides which models get 1M.
	usable := agentDir == "" || installed(cfg.Provider)

	var (
		plans *planCache
		login *loginCheck
	)

	switch {
	case !usable:
	case canWait(&cfg, agentDir):
		plans, usable, login = newPlanCache(cfg.Provider, planFile(agentDir)), false, &loginCheck{}
	default:
		plans, usable = findPlan(&cfg, agentDir)
	}

	b := bridge.New(bridge.Deps{
		Config: cfg, AgentDir: agentDir, ConfigDirName: configDirName, Spawn: ccproto.Spawn, Now: time.Now,
		Debug: os.Getenv("CLAUDE_BRIDGE_DEBUG") == "1",
	})

	return &app{
		bridge: b, config: cfg, agentDir: agentDir, plans: plans, usable: usable, login: login,
	}
}

// installed reports whether there is a Claude Code to run.
func installed(p *config.ProviderConfig) bool {
	if p.PathToClaudeCodeExecutable != nil && *p.PathToClaudeCodeExecutable != "" {
		_, err := os.Stat(*p.PathToClaudeCodeExecutable)

		return err == nil
	}

	_, err := ccproto.ResolveExecutable("")

	return err == nil
}

// findPlan sets the plan cfg leaves open and reports whether an account can be used. The cache is nil when the plan is
// configured, which applies to every profile and stands for a login.
func findPlan(cfg *config.Config, agentDir string) (plans *planCache, loggedIn bool) {
	if cfg.Provider.Plan != nil {
		return nil, true
	}

	plans = newPlanCache(cfg.Provider, planFile(agentDir))
	if agentDir == "" {
		plans.plans[""] = ""

		return plans, true
	}

	return plans, plans.apply(cfg, agentDir)
}

// planFile is where the detected plans are kept; "" outside a host.
func planFile(agentDir string) string {
	if agentDir == "" {
		return ""
	}

	return filepath.Join(appdir.Cache(agentDir, "pig-claude-agent"), "plans.json")
}

// accountsFile is the file the account profiles are written to; "" outside a host.
func (a *app) accountsFile() string {
	if a.agentDir == "" {
		return ""
	}

	return config.GlobalConfigPath(a.agentDir)
}

// accountsSource is the file profiles are read from: claude.json, or the older file while claude.json does not exist.
func (a *app) accountsSource() string {
	if a.agentDir == "" {
		return ""
	}

	return config.ReadPath(a.agentDir)
}

// useAccount switches the session to profile name ("" for the default login) and closes its running Claude Code.
func (a *app) useAccount(ctx sdk.Context, cfg accounts.Config, name string) {
	branch, _ := ctx.SessionManager().GetBranch(nil)
	id, _ := ctx.SessionManager().GetSessionID()

	a.bridge.SwitchAccount(id, cfg.Dir(name))
	a.adopt(ctx, cfg, name, accounts.Recorded(branch))
}

// adopt makes name the session's account and records it in the session, so a resume keeps it.
func (a *app) adopt(ctx sdk.Context, cfg accounts.Config, name, recorded string) {
	a.setAccount(name)

	if plan, ok := a.plans.forDir(cfg.Dir(name)); ok {
		a.bridge.SetPlan(plan)
	}

	if name != recorded {
		_ = ctx.AppendEntry(accounts.EntryType, map[string]any{"profile": name}) // the session entry is best effort
	}
}

// setAccount records the session's account profile.
func (a *app) setAccount(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.account = name
}

// currentAccount is the session's account profile, "" for the default login.
func (a *app) currentAccount() string {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.account
}

// provider is the claude-bridge provider with the models p allows.
func (a *app) provider(p *config.ProviderConfig) sdk.ProviderConfig {
	return sdk.ProviderConfig{
		"name": providerName, "baseUrl": ProviderID, "apiKey": "not-used", "api": ProviderID,
		"models": providerModels(p), "streamSimple": a.streamSimple,
	}
}
