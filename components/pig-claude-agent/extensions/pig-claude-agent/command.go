package pigclaudeagent

import (
	"errors"
	"maps"
	"slices"

	"github.com/8-six/piglin/extensions/pig-kit/subcommand"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/accounts"
)

// ClaudeCommand is /claude, the one command of the bridge: fast mode and the Claude accounts.
const (
	ClaudeCommand     = "claude"
	claudeDescription = "Claude Code: fast mode and accounts"
	defaultAccount    = "(default)"
)

// errClaudeUsage is what /claude answers to a subcommand it does not know.
var errClaudeUsage = errors.New("usage: /claude fast [on|off] | account [name] [now] | add <name> | remove <name>")

// claudeCommand is /claude <subcommand> [args].
func claudeCommand(a *app) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		sub, rest := subcommand.Split(args)

		switch sub {
		case "fast":
			return fastCommand(a, ctx, rest)
		case "account":
			return accountCommand(a, ctx, rest)
		case "add":
			return addAccount(a, ctx, rest)
		case "remove":
			return removeAccount(a, ctx, rest)
		default:
			return errClaudeUsage
		}
	}
}

// subcommands are what /claude completes.
func subcommands(a *app) []subcommand.Command {
	profiles := func() ([]subcommand.Item, error) {
		cfg, err := accounts.Load(a.accountsSource())
		if err != nil {
			return nil, err
		}

		return subcommand.Fixed(slices.Sorted(maps.Keys(cfg.Profiles))...)()
	}

	return []subcommand.Command{
		{Name: "fast", Description: "Turn fast mode on or off", Args: subcommand.Fixed("on", "off")},
		{Name: "account", Description: "Choose the account of this workspace", Args: profiles},
		{Name: "add", Description: "Add an account: <name>", Args: subcommand.Free},
		{Name: "remove", Description: "Forget an account", Args: profiles},
	}
}

// errFastUsage is what /claude fast answers to an argument that is neither on nor off.
var errFastUsage = errors.New("usage: /claude fast [on|off]")

// fastCommand is /claude fast [on|off]; without an argument it toggles.
func fastCommand(a *app, ctx sdk.Context, arg string) error {
	switch arg {
	case "":
		a.bridge.SetFastMode(!a.bridge.FastMode())
	case "on":
		a.bridge.SetFastMode(true)
	case "off":
		a.bridge.SetFastMode(false)
	default:
		return errFastUsage
	}

	state := "off"
	if a.bridge.FastMode() {
		state = "on (from the next turn, on models that support it)"
	}

	ctx.Notify("Claude fast mode "+state, "info")

	return nil
}
