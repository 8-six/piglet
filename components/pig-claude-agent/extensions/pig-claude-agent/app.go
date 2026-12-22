package pigclaudeagent

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/accounts"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/bridge"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccproto"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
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

	mu      sync.Mutex // guards account
	account string     // the session's account profile, "" for the default login
}

// newApp loads the configuration, finds the plan and builds the bridge.
func newApp() *app {
	agentDir, _ := sdk.AgentDir()
	configDirName, _ := sdk.ConfigDirName()
	cfg := config.Load(agentDir)

	// Known before the provider registers, since the plan decides which models get 1M.
	plans := findPlan(&cfg, agentDir)

	b := bridge.New(bridge.Deps{
		Config: cfg, AgentDir: agentDir, ConfigDirName: configDirName, Spawn: ccproto.Spawn, Now: time.Now,
		Debug: os.Getenv("CLAUDE_BRIDGE_DEBUG") == "1",
	})

	return &app{bridge: b, config: cfg, agentDir: agentDir, plans: plans}
}

// findPlan fills the plan cfg leaves open and returns the cache that answers for the other account profiles. A
// configured plan wins for every profile, so there is no cache then. Outside a host nothing is asked.
func findPlan(cfg *config.Config, agentDir string) *planCache {
	if cfg.Provider.Plan != nil {
		return nil
	}

	plans := newPlanCache(cfg.Provider, planFile(agentDir))
	if agentDir == "" {
		plans.plans[""] = ""

		return plans
	}

	plan, err := plans.lookup("")
	if err != nil {
		cfg.Problems = append(cfg.Problems, fmt.Sprintf("claude-bridge: plan detection failed: %v", err))
	}

	if plan != "" {
		cfg.Provider.Plan = &plan
	}

	return plans
}

// planFile is where the detected plans are kept; "" outside a host.
func planFile(agentDir string) string {
	if agentDir == "" {
		return ""
	}

	return filepath.Join(filepath.Dir(config.GlobalConfigPath(agentDir)), "plans.json")
}

// accountsFile is the file the account profiles are written to; "" outside a host.
func (a *app) accountsFile() string {
	if a.agentDir == "" {
		return ""
	}

	return config.GlobalConfigPath(a.agentDir)
}

// accountsSource is the file the account profiles are read from, which is the reference's older file while claude.json
// does not exist; "" outside a host.
func (a *app) accountsSource() string {
	if a.agentDir == "" {
		return ""
	}

	return config.ReadPath(a.agentDir)
}

// useAccount moves the running session to profile name at once ("" for the default login): its live Claude Code is
// closed and the next turn starts on the new account.
func (a *app) useAccount(ctx sdk.Context, cfg accounts.Config, name string) {
	branch, _ := ctx.SessionManager().GetBranch(nil)
	id, _ := ctx.SessionManager().GetSessionID()

	a.bridge.SwitchAccount(id, cfg.Dir(name))
	a.adopt(ctx, cfg, name, accounts.Recorded(branch))
}

// adopt makes name the session's account: its plan names the usage events, and the session records it, so a resume
// keeps it, when it differs from the one recorded.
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

// provider is the claude-bridge provider.
func (a *app) provider() sdk.ProviderConfig {
	return sdk.ProviderConfig{
		"name": providerName, "baseUrl": ProviderID, "apiKey": "not-used", "api": ProviderID,
		"models": providerModels(a.config.Provider), "streamSimple": a.streamSimple,
	}
}
