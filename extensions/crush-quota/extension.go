// Package crushquota is the crush-quota extension of pig-crush: provider usage, published on the pig-crush:quota event.
package crushquota

import (
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// Extension is the factory PiG calls. It registers quota fetching. Claude Code usage comes from crush-provider-claude,
// which publishes the same event itself.
func Extension() *sdk.Extension {
	e := sdk.New("crush-quota")

	fetchers := make([]*quotaFetch, 0, len(sources()))

	for _, src := range sources() {
		fetchers = append(fetchers, &quotaFetch{ext: e, src: src})
	}

	e.OnSessionStart(func(ctx sdk.Context, data map[string]any) (any, error) {
		for _, fetch := range fetchers {
			_, _ = fetch.Refresh(ctx, data) // the next event fetches again
		}

		return nil, nil //nolint:nilnil // PiG handler
	})

	for _, event := range []string{sdk.EventModelSelect, sdk.EventAgentStart, sdk.EventAgentEnd} {
		for _, fetch := range fetchers {
			e.OnEvent(event, fetch.Refresh)
		}
	}

	return e
}
