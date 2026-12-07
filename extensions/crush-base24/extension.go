package crushbase24

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// Extension is the factory PiG calls. It registers the handler that writes the themes where PiG discovers them and
// selects the configured one.
func Extension() *sdk.Extension {
	e := sdk.New("crush-base24")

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

// applyConfigured selects the configured Base24 theme. PiG reads the theme setting before any extension has written its
// theme files, so on a first run, or after a scheme update, it does not know the theme yet and falls back; PiG loads
// the discovered themes only after the handler returns, hence the retries.
func applyConfigured(ctx sdk.Context) {
	name := configuredTheme()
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

// configuredTheme is the global theme setting when it names one of this extension's themes, else "".
func configuredTheme() string {
	agentDir, err := sdk.AgentDir()
	if err != nil {
		return ""
	}

	data, err := os.ReadFile(filepath.Join(agentDir, "settings.json")) //nolint:gosec // PiG's settings file
	if err != nil {
		return ""
	}

	var settings struct {
		Theme string `json:"theme"`
	}

	if json.Unmarshal(data, &settings) != nil || !strings.HasPrefix(settings.Theme, Prefix) {
		return ""
	}

	return settings.Theme
}
