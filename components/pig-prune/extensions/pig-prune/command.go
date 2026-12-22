package pigprune

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-prune/internal/engine"
)

var (
	errSetUsage  = errors.New("usage: /prune set <key> <value>")
	errHandUsage = errors.New("usage: /prune hand <call id>")
)

// pruneDescription is /prune's help line.
const pruneDescription = "Context pruning: /prune now|on|off|reload|status|stats|set <key> <value>|" +
	"hand <call id>|restore <call id>"

// pruneCommand is /prune's command handler: silent flags, settings reload/set, hand prune, restore, status and stats.
func pruneCommand(p *engine.State, timer *preExpiryTimer) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		timer.cancel()
		p.CancelPreExpiry()

		err := runPrune(ctx, p, args)
		showStatus(ctx, p)
		publish(ctx, p)

		return err
	}
}

// restoreArg is the /prune subcommand the restore overlay sends.
const restoreArg = "restore"

func runPrune(ctx sdk.Context, p *engine.State, args string) error {
	trimmed := strings.TrimSpace(args)
	sub, rest, _ := strings.Cut(trimmed, " ")
	rest = strings.TrimSpace(rest)

	switch sub {
	case restoreArg:
		return restorePrune(ctx, p, rest)
	case "hand":
		return handPrune(ctx, p, rest)
	case "set":
		return setPrune(ctx, p, rest)
	case "reload":
		return reloadPrune(ctx, p)
	case "status":
		return statusPrune(ctx, p)
	case "stats":
		return statsPrune(ctx, p)
	default:
		return p.Command(args)
	}
}

func restorePrune(ctx sdk.Context, p *engine.State, id string) error {
	e, err := p.Unprune(id)
	if err != nil {
		return err
	}

	err = ctx.AppendEntry(engine.EntryType, e)
	if err != nil {
		return fmt.Errorf("save the restore of %s: %w", id, err)
	}

	return nil
}

func setPrune(ctx sdk.Context, p *engine.State, rest string) error {
	key, value, _ := strings.Cut(rest, " ")
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)

	if key == "" || value == "" {
		return errSetUsage
	}

	err := p.SetSetting(key, value)
	if err != nil {
		return err
	}

	checkProtectedTools(ctx, p)

	if ctx.HasUI() {
		ctx.Notify("Set "+key+" = "+value, "info")
	}

	return nil
}

func reloadPrune(ctx sdk.Context, p *engine.State) error {
	err := p.ReloadSettings()
	if err != nil {
		return err
	}

	checkProtectedTools(ctx, p)

	if ctx.HasUI() {
		ctx.Notify("Pruning settings reloaded.", "info")
	}

	return nil
}

func statusPrune(ctx sdk.Context, p *engine.State) error {
	if !ctx.HasUI() {
		return nil
	}

	window, used := 0, (*int)(nil)

	usage, err := ctx.GetContextUsage()
	if err == nil && usage != nil {
		window, used = usage.ContextWindow, usage.Tokens
	}

	model := modelOf(ctx)
	host, _ := hostCompaction(ctx, model)
	ctx.Notify(p.StatusReport(model, window, used, host), "info")

	return nil
}

func statsPrune(ctx sdk.Context, p *engine.State) error {
	if ctx.HasUI() {
		ctx.Notify(p.StatsReport(), "info")
	}

	return nil
}

// handPrune confirms a warm hand prune when the UI can ask, then saves the hand prune entry.
func handPrune(ctx sdk.Context, p *engine.State, id string) error {
	if id == "" {
		return errHandUsage
	}

	target, err := p.HandTarget(id)
	if err != nil {
		return err
	}

	if target.Warm && ctx.HasUI() {
		answer, err := ctx.Confirm("Prune while the cache is warm?",
			fmt.Sprintf("Pruning %s (%s, %s tokens) invalidates the warm prompt cache and pays a rebuild on the next request.",
				target.ID, target.Tool, engine.Short(target.Tokens)))
		if err != nil {
			return err
		}

		confirmed, _ := answer.(bool)
		if !confirmed {
			return nil
		}
	}

	e, err := p.HandPrune(id)
	if err != nil {
		return err
	}

	err = ctx.AppendEntry(engine.EntryType, e)
	if err != nil {
		return fmt.Errorf("save the hand prune of %s: %w", id, err)
	}

	return nil
}
