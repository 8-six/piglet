package crushproviderclaude

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/bridge"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccproto"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/config"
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

// newApp loads the configuration, detects the plan and builds the bridge. Outside a host the agent directory is "",
// which leaves the config unread, the logs beside the cwd and never spawns claude.
func newApp() *app {
	agentDir, _ := sdk.AgentDir()
	configDirName, _ := sdk.ConfigDirName()
	cfg := config.Load(agentDir)

	// Detected before the provider registers, since the plan decides which models get 1M. A plan set in the file wins
	// for every account; otherwise each account profile detects its own.
	configured := cfg.Provider.Plan != nil
	if agentDir != "" && !configured {
		plan, err := bridge.DetectPlan(context.Background(), cfg.Provider)
		if err != nil {
			cfg.Problems = append(cfg.Problems, fmt.Sprintf("claude-bridge: plan detection failed: %v", err))
		}

		if plan != "" {
			cfg.Provider.Plan = &plan
		}
	}

	b := bridge.New(bridge.Deps{
		Config:        cfg,
		AgentDir:      agentDir,
		ConfigDirName: configDirName,
		Spawn:         ccproto.Spawn,
		Now:           time.Now,
		Debug:         os.Getenv("CLAUDE_BRIDGE_DEBUG") == "1",
	})

	return &app{bridge: b, config: cfg, agentDir: agentDir, plans: newPlanCache(cfg.Provider, configured)}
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
