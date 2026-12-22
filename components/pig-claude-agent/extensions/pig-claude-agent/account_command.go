package pigclaudeagent

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/accounts"
)

// accountCommand is /claude account [name] [now].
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
var errNoHost = errors.New("Claude accounts need PiG's agent directory") //nolint:staticcheck

// pickAccount asks which profile to use, the current one marked, then whether to switch now.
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

// addAccount is /claude add <name>: a profile on a Claude config directory of its own, ~/.claude-<name>.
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

// removeAccount is /claude remove <name>: it forgets the profile and the workspaces that use it.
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

// account picks the session's account profile at session start: the one recorded in the session, else the workspace's.
func account(a *app) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		defer func() { _ = recover() }()

		cfg, err := accounts.Load(a.accountsSource())
		if err != nil || len(cfg.Profiles) == 0 {
			return nil, nil
		}

		branch, _ := ctx.SessionManager().GetBranch(nil)
		recorded := accounts.Recorded(branch)
		name, notice := cfg.Choose(ctx.Cwd(), recorded)

		id, _ := ctx.SessionManager().GetSessionID()
		a.bridge.SetAccountDir(id, cfg.Dir(name))
		a.adopt(ctx, cfg, name, recorded)

		if notice != "" && ctx.HasUI() {
			ctx.Notify(notice, "warning")
		}

		return nil, nil
	}
}
