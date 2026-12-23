package pigclaudeagent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/config"
)

// loginCheck asks Claude Code for its login while the session already runs.
type loginCheck struct {
	once sync.Once
	done sync.WaitGroup
}

// offerLater registers the provider when Claude Code answers that it is logged in.
func offerLater(a *app) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		a.login.once.Do(func() {
			a.login.done.Go(func() {
				err := a.checkLogin(ctx)
				if err != nil {
					ctx.Notify(fmt.Sprintf("Claude models are not available: %v", err), "warning")
				}
			})
		})

		return nil, nil
	}
}

// checkLogin finds the plan and offers the provider's models. A missing login is no error.
func (a *app) checkLogin(ctx sdk.Context) error {
	found := *a.config.Provider // requests read the configured one meanwhile
	cfg := config.Config{Provider: &found}

	if !a.plans.apply(&cfg, a.agentDir) {
		return nil
	}

	a.bridge.SetLogin(&found)

	err := ctx.ModelRegistry().RegisterProvider(ProviderID, a.provider(&found))
	if err != nil {
		return fmt.Errorf("register the provider: %w", err)
	}

	return nil
}

// canWait reports whether PiG can start before Claude Code answers: the plan is open and not stored, and the session
// starts on another provider's model.
func canWait(cfg *config.Config, agentDir string) bool {
	if cfg.Provider.Plan != nil || agentDir == "" {
		return false
	}

	_, known := newPlanCache(cfg.Provider, planFile(agentDir)).stored()[""]

	return !known && !startsOnClaude(agentDir, os.Args[1:])
}

// startsOnClaude reports whether args or the settings may pick a Claude model. Without a model in either, PiG takes the
// first one it is offered.
func startsOnClaude(agentDir string, args []string) bool {
	if slices.ContainsFunc(args, func(arg string) bool { return strings.Contains(arg, ProviderID) }) {
		return true
	}

	project, _ := sdk.ConfigDirName() // relative to the working directory
	picked := slices.ContainsFunc(args, func(arg string) bool { return strings.HasPrefix(arg, "--model") })

	for _, dir := range []string{agentDir, project} {
		//nolint:gosec // G304: PiG's own settings files; a missing one picks nothing
		data, _ := os.ReadFile(filepath.Join(dir, "settings.json"))

		if bytes.Contains(data, []byte(`"`+ProviderID+`"`)) || bytes.Contains(data, []byte(`"`+ProviderID+`/`)) {
			return true // the default provider, or a model of the scope
		}

		var settings struct {
			DefaultProvider string `json:"defaultProvider"`
		}

		if json.Unmarshal(data, &settings) == nil && settings.DefaultProvider != "" {
			picked = true
		}
	}

	return !picked
}
