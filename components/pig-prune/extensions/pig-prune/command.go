package pigprune

import (
	"errors"
	"fmt"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/cards"
	"github.com/8-six/piglin/extensions/pig-kit/reportscreen"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/8-six/piglin/extensions/pig-kit/subcommand"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-prune/internal/engine"
)

var (
	errSetUsage  = errors.New("/prune set needs a key and a value")
	errHandUsage = errors.New("/prune hand needs the ID of a tool call")
)

// pruneDescription is /prune's help line.
const pruneDescription = "Remove old tool results from the context"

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

// Subcommands of /prune that other files name.
const (
	restoreArg = "restore" // sent by the restore overlay
	resultsArg = "results"
)

func runPrune(ctx sdk.Context, p *engine.State, args string) error {
	sub, rest := subcommand.Split(args)

	switch sub {
	case "now":
		return pruneNow(ctx, p)
	case resultsArg:
		return showResults(ctx, p)
	case restoreArg:
		return restorePrune(ctx, p, rest)
	case "hand":
		return handPrune(ctx, p, rest)
	case "set":
		return setPrune(ctx, p, rest)
	case "reload":
		return reloadPrune(ctx, p)
	case "", "status":
		return statusPrune(ctx, p)
	case "stats":
		return statsPrune(ctx, p)
	default:
		return p.Command(args)
	}
}

// pruneNow lets the next request prune whatever it costs, and says how much waits for that.
func pruneNow(ctx sdk.Context, p *engine.State) error {
	err := p.Command("now")
	if err != nil || !ctx.HasUI() {
		return err
	}

	f := p.Figures(modelOf(ctx), 0, nil, engine.CompactionSettings{})
	if f.PendingResults+f.QueuedCompress == 0 {
		ctx.Notify("Nothing to prune.", "info")

		return nil
	}

	ctx.Notify(fmt.Sprintf("Pruning %s (%s tokens) on the next request.",
		rowtext.Plural(f.PendingResults+f.QueuedCompress, "result"), engine.Short(f.PendingTokens+f.QueuedTokens)), "info")

	return nil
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

	return openReport(ctx, "Pruning", p.StatusReport(model, window, used, host))
}

func statsPrune(ctx sdk.Context, p *engine.State) error {
	if !ctx.HasUI() {
		return nil
	}

	return openReport(ctx, "Pruning statistics", p.StatsReport())
}

func openReport(ctx sdk.Context, title, text string) error {
	paint := cards.Painter(ctx)

	return reportscreen.OpenFields(ctx, title, paint, text)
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
