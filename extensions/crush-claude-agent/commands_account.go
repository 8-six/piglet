package crushclaudeagent

import (
	"fmt"
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-claude-agent/internal/accounts"
)

const (
	// AccountCommand is the command that chooses the Claude account of the workspace.
	AccountCommand     = "account"
	accountDescription = "Choose the Claude account for this workspace (next new session)"
	defaultAccount     = "(default)"
)

// accountCommand is /account [name]: it records the workspace's account profile for the next new session. Without a
// name it offers a picker.
func accountCommand(a *app) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		file, source := a.accountsFile(), a.accountsSource()

		cfg, err := accounts.Load(source)
		if err != nil {
			return fmt.Errorf("read the account profiles: %w", err)
		}

		if len(cfg.Profiles) == 0 {
			ctx.Notify("No accounts: add accounts.profiles to "+file+" (name → Claude config directory).", "info")

			return nil
		}

		name := strings.TrimSpace(args)
		if name == "" {
			var picked bool

			name, picked, err = pickAccount(ctx, cfg)
			if err != nil || !picked {
				return err
			}
		}

		if name == defaultAccount {
			name = ""
		}

		err = accounts.SetWorkspace(source, file, ctx.Cwd(), name)
		if err != nil {
			return fmt.Errorf("record the account: %w", err)
		}

		shown := name
		if shown == "" {
			shown = "the default"
		}

		ctx.Notify(
			fmt.Sprintf("This workspace uses %s from the next new session; this one keeps its account.", shown), "info",
		)

		return nil
	}
}

// pickAccount asks which profile to use. Without a screen it lists the names, and a cancelled picker picks nothing;
// both report false.
func pickAccount(ctx sdk.Context, cfg accounts.Config) (name string, picked bool, err error) {
	if !ctx.HasUI() {
		ctx.Notify("Accounts: "+strings.Join(cfg.Names(), ", "), "info")

		return "", false, nil
	}

	choice, ok, err := ctx.Select("Claude account for this workspace", append(cfg.Names(), defaultAccount))
	if err != nil {
		return "", false, fmt.Errorf("choose the account: %w", err)
	}

	if !ok {
		return "", false, nil
	}

	name, _ = choice.(string)

	return name, true, nil
}
