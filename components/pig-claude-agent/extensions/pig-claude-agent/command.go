package pigclaudeagent

import (
	"errors"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// ClaudeCommand is /claude, the one command of the bridge: fast mode and the Claude accounts.
const (
	ClaudeCommand     = "claude"
	claudeDescription = "Claude Code: fast [on|off], account [name] [now], add <name>, remove <name>"
	defaultAccount    = "(default)"
)

// errClaudeUsage is what /claude answers to a subcommand it does not know.
var errClaudeUsage = errors.New("usage: /claude fast [on|off] | account [name] [now] | add <name> | remove <name>")

// claudeCommand is /claude <subcommand> [args].
func claudeCommand(a *app) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		sub, rest, _ := strings.Cut(strings.TrimSpace(args), " ")
		rest = strings.TrimSpace(rest)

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
