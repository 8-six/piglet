package crushproviderclaude

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/accounts"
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

// accountCommand is /claude account [name] [now]. It records the workspace's account; "now" also moves this session to
// it at once, otherwise the session keeps its account and the next new session uses the new one. Without a name it
// offers a picker, then asks when.
func accountCommand(a *app, ctx sdk.Context, args string) error {
	if a.agentDir == "" {
		return errNoHost
	}

	cfg, err := accounts.Load(a.accountsSource())
	if err != nil {
		return fmt.Errorf("read the account profiles: %w", err)
	}

	if len(cfg.Profiles) == 0 {
		ctx.Notify("No Claude accounts yet: add one with /claude add <name>.", "info")

		return nil
	}

	name, when, _ := strings.Cut(args, " ")
	now := strings.TrimSpace(when) == "now"

	if name == "" {
		var picked bool

		name, now, picked, err = pickAccount(ctx, cfg, a.currentAccount())
		if err != nil || !picked {
			return err
		}
	}

	if name == defaultAccount {
		name = ""
	}

	err = accounts.SetWorkspace(a.accountsSource(), a.accountsFile(), ctx.Cwd(), name)
	if err != nil {
		return fmt.Errorf("record the account: %w", err)
	}

	shown := name
	if shown == "" {
		shown = "the default login"
	}

	if !now {
		ctx.Notify(fmt.Sprintf("This workspace uses %s from the next new session; this one keeps its account.", shown),
			"info")

		return nil
	}

	a.useAccount(ctx, cfg, name)
	ctx.Notify(fmt.Sprintf("This session now uses %s; the next turn starts Claude Code on it.", shown), "info")

	return nil
}

// errNoHost is the error of an account subcommand run without PiG's agent directory, where the profiles live.
//
//nolint:staticcheck // error text kept as the reference words it
var errNoHost = errors.New("Claude accounts need PiG's agent directory")

// pickAccount asks which profile to use, the current one marked, then whether to switch now. Without a screen it lists
// the names, and a cancelled picker picks nothing; both report false.
//
//nolint:revive // the shape follows the reference
func pickAccount(ctx sdk.Context, cfg accounts.Config, current string) (name string, now, picked bool, err error) {
	names := append(cfg.Names(), defaultAccount)

	if !ctx.HasUI() {
		ctx.Notify("Claude accounts: "+strings.Join(names, ", "), "info")

		return "", false, false, nil
	}

	if current == "" {
		current = defaultAccount
	}

	choice, ok, err := ctx.Select("Claude account (now: "+current+")", names)
	if err != nil || !ok {
		return "", false, false, wrapPick(err)
	}

	name, _ = choice.(string)

	const nextSession, thisSession = "From the next new session", "Now, in this session"

	when, ok, err := ctx.Select("Switch to "+name, []string{thisSession, nextSession})
	if err != nil || !ok {
		return "", false, false, wrapPick(err)
	}

	return name, when == thisSession, true, nil
}

func wrapPick(err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("choose the account: %w", err)
}

// accountName is what an account may be called: it names its directory, so letters, digits, "-" and "_" only.
var accountName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// errAccountName is the error for a name accountName refuses.
var errAccountName = errors.New("an account name is 1 to 40 letters, digits, - or _")

// addAccount is /claude add <name>: a profile on a Claude config directory of its own, ~/.claude-<name>. Logging in is
// Claude Code's own /login, run by the user in that directory, so the login stays Claude Code's and nothing copies it.
func addAccount(a *app, ctx sdk.Context, name string) error {
	if a.agentDir == "" {
		return errNoHost
	}

	if !accountName.MatchString(name) {
		return errAccountName
	}

	stored := "~/.claude-" + name

	err := accounts.AddProfile(a.accountsSource(), a.accountsFile(), name, stored)
	if err != nil {
		return fmt.Errorf("add the account: %w", err)
	}

	cfg, err := accounts.Load(a.accountsFile())
	if err != nil {
		return fmt.Errorf("read the account profiles: %w", err)
	}

	err = os.MkdirAll(cfg.Dir(name), 0o700)
	if err != nil {
		return fmt.Errorf("make the account directory: %w", err)
	}

	ctx.Notify(fmt.Sprintf("Added %s. Log in once in a terminal: CLAUDE_CONFIG_DIR=%s claude, then /login. "+
		"Use it with /claude account %s.", name, stored, name), "info")

	return nil
}

// removeAccount is /claude remove <name>: it forgets the profile and the workspaces that use it. The directory stays,
// since it holds that account's login; the notice names it.
func removeAccount(a *app, ctx sdk.Context, name string) error {
	if a.agentDir == "" {
		return errNoHost
	}

	if name == "" {
		return errClaudeUsage
	}

	dir, err := accounts.RemoveProfile(a.accountsSource(), a.accountsFile(), name)
	if err != nil {
		return fmt.Errorf("remove the account: %w", err)
	}

	ctx.Notify(fmt.Sprintf("Removed %s. Its login stays in %s; delete that directory to log it out for good.", name,
		dir), "info")

	return nil
}
