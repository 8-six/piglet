package crushclaudeagent

import (
	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-claude-agent/internal/accounts"
)

// accountStatus is the status key that names the session's account.
const accountStatus = "claude-account"

// account picks the session's account profile at session start: the one recorded in the session, else the workspace's.
// Without "accounts.profiles" in claude.json it does nothing.
func account(a *app) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		defer func() { _ = recover() }()

		cfg, err := accounts.Load(a.accountsSource())
		if err != nil || len(cfg.Profiles) == 0 {
			return nil, nil
		}

		id, _ := ctx.SessionManager().GetSessionID()
		branch, _ := ctx.SessionManager().GetBranch(nil)
		recorded := accounts.Recorded(branch)

		name, notice := cfg.Choose(ctx.Cwd(), recorded)
		a.bridge.SetAccountDir(id, cfg.Dir(name))
		a.setAccount(name)

		if plan, ok := a.plans.forDir(cfg.Dir(name)); ok {
			a.bridge.SetPlan(host{ctx}, plan)
		}

		if name != "" && name != recorded {
			_ = ctx.AppendEntry(accounts.EntryType, map[string]any{"profile": name})
		}

		if !ctx.HasUI() {
			return nil, nil
		}

		if notice != "" {
			ctx.Notify(notice, "warning")
		}

		if name != "" {
			ctx.SetStatus(accountStatus, "account: "+name)
		} else {
			ctx.ClearStatus(accountStatus)
		}

		return nil, nil
	}
}
