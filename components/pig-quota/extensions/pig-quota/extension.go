// Package pigquota is the pig-quota extension: the plan usage of the model's provider, read from the provider's usage
// endpoint, published on the pig:quota event and shown by /quota and in the status line. It runs in plain PiG and needs
// no frontend.
package pigquota

import (
	"github.com/8-six/truffle/extensions/pig-kit/settingspage"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-quota/providers"
)

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("pig-quota")
	kept := &published{}

	fetchers := make([]*quotaFetch, 0, len(sources()))

	for _, src := range sources() {
		fetchers = append(fetchers, &quotaFetch{ext: e, src: src})
	}

	var (
		listening bool
		pages     settingspage.Announcer
	)

	e.OnSessionStart(func(ctx sdk.Context, data map[string]any) (any, error) {
		if !listening {
			// Events are best effort: without the bus /quota shows nothing.
			_, _ = ctx.Events().On(providers.Channel, func(ctx sdk.Context, payload any) error {
				if kept.Store(payload) {
					showStatus(ctx, kept)
				}

				return nil
			})
			listening = true
		}

		if path := settingsPath(agentDir()); path != "" {
			pages.Announce(ctx, settingsPage(path))
		}

		for _, fetch := range fetchers {
			_, _ = fetch.Refresh(ctx, data) // the next event fetches again
		}

		return nil, nil //nolint:nilnil // PiG handler
	})

	for _, event := range []string{sdk.EventModelSelect, sdk.EventAgentStart, sdk.EventAgentEnd} {
		for _, fetch := range fetchers {
			e.OnEvent(event, fetch.Refresh)
		}

		e.OnEvent(event, func(ctx sdk.Context, _ map[string]any) (any, error) {
			showStatus(ctx, kept)

			return nil, nil //nolint:nilnil // PiG handler
		})
	}

	e.Command("quota", "The provider's plan usage and quota", quotaCommand(kept))

	return e
}

// showStatus puts the current provider's windows in the status line, or clears it.
func showStatus(ctx sdk.Context, kept *published) {
	if !ctx.HasUI() {
		return
	}

	text := ""
	if readQuotaSettings().ShowStatus() {
		text = kept.Status(ctx.ModelProvider())
	}

	ctx.SetStatus("pig-quota", text)
}
