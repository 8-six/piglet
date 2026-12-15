package crushtodo

import "github.com/Pi-in-Go/PiG/extensions/sdk"

// onEvents registers the handlers that keep the list in step with the session.
//
// The branch holds the last list, so a start, a tree move or a compaction rebuilds it; every turn publishes it again,
// since the crush extension may subscribe after the start.
func onEvents(e *sdk.Extension, a *app) {
	for _, event := range []string{sdk.EventSessionStart, sdk.EventSessionTree, sdk.EventSessionCompact} {
		e.OnEvent(event, func(ctx sdk.Context, _ map[string]any) (any, error) {
			entries, err := ctx.SessionManager().GetBranch(nil)
			if err == nil {
				a.set(fromEntries(entries))
			}

			a.show(ctx)

			return nil, nil //nolint:nilnil // PiG's handler signature
		})
	}

	e.OnEvent(sdk.EventTurnEnd, func(ctx sdk.Context, _ map[string]any) (any, error) {
		_ = ctx.Events().Emit(channel, a.get()) // events are best effort; without the bus the panel stays empty

		return nil, nil //nolint:nilnil // PiG's handler signature
	})
}
