// Package pigbase24 is the pig-base24 extension of truffle. It converts embedded Base24 schemes into PiG themes.
package pigbase24

import (
	"fmt"
	"strings"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// Prefix starts the id of every theme this extension registers.
const Prefix = "base24-"

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("pig-base24")

	e.OnEvent(sdk.EventResourcesDiscover, func(ctx sdk.Context, _ map[string]any) (any, error) {
		agentDir, err := sdk.AgentDir()
		if err != nil {
			return nil, fmt.Errorf("find the agent directory: %w", err)
		}

		themes, _ := Themes()

		paths, err := Write(Dir(agentDir), themes)
		if err != nil {
			return nil, err
		}

		go applyConfigured(ctx)

		return map[string]any{"themePaths": paths}, nil
	})

	return e
}

const (
	applyTries = 50
	applyWait  = 100 * time.Millisecond
)

// applyConfigured selects the configured Base24 theme.
func applyConfigured(ctx sdk.Context) {
	name := configuredTheme(ctx)
	if name == "" {
		return
	}

	for range applyTries {
		time.Sleep(applyWait)

		if ok, _ := ctx.SetTheme(name); ok {
			return
		}
	}
}

// configuredTheme is the effective theme setting when it names one of this extension's themes, else "".
func configuredTheme(ctx sdk.Context) string {
	settings, err := ctx.GetSettings()
	if err != nil {
		return ""
	}

	theme, _ := settings["theme"].(string)
	if !strings.HasPrefix(theme, Prefix) {
		return ""
	}

	return theme
}
