package crushcacheawareprune

import (
	"fmt"
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

// pruneDescription is /prune's help line.
const pruneDescription = "Context pruning: /prune now, /prune on, /prune off, /prune restore <call id>"

// pruneCommand is /prune now, on and off, which only set a flag and update the footer, and /prune restore <id>, which
// the restore overlay sends to bring one pruned result back for good. The figures are in the context overlay.
func pruneCommand(p *engine.State) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		err := runPrune(ctx, p, args)
		if err != nil {
			return err
		}

		showStatus(ctx, p)
		publish(ctx, p)

		return nil
	}
}

// restoreArg is the /prune subcommand the restore overlay sends.
const restoreArg = "restore"

func runPrune(ctx sdk.Context, p *engine.State, args string) error {
	sub, id, _ := strings.Cut(strings.TrimSpace(args), " ")
	if sub != restoreArg {
		return p.Command(args)
	}

	e, err := p.Unprune(strings.TrimSpace(id))
	if err != nil {
		return err
	}

	err = ctx.AppendEntry(engine.EntryType, e)
	if err != nil {
		return fmt.Errorf("save the restore of %s: %w", id, err)
	}

	return nil
}
