package crushproviderclaude

import (
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/accounts"
)

// account picks the session's account profile at session start: the one recorded in the session, else the workspace's.
// Without "accounts.profiles" in claude.json it does nothing.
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

// useAccount moves the running session to profile name at once ("" for the default login): its live Claude Code is
// closed and the next turn starts on the new account.
func (a *app) useAccount(ctx sdk.Context, cfg accounts.Config, name string) {
	branch, _ := ctx.SessionManager().GetBranch(nil)
	id, _ := ctx.SessionManager().GetSessionID()

	a.bridge.SwitchAccount(id, cfg.Dir(name))
	a.adopt(ctx, cfg, name, accounts.Recorded(branch))
}

// adopt makes name the session's account: its plan names the usage events, and the session records it, so a resume
// keeps it, when it differs from the one recorded.
func (a *app) adopt(ctx sdk.Context, cfg accounts.Config, name, recorded string) {
	a.setAccount(name)

	if plan, ok := a.plans.forDir(cfg.Dir(name)); ok {
		a.bridge.SetPlan(plan)
	}

	if name != recorded {
		_ = ctx.AppendEntry(accounts.EntryType, map[string]any{"profile": name}) // the session entry is best effort
	}
}

// setAccount records the session's account profile.
func (a *app) setAccount(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.account = name
}

// currentAccount is the session's account profile, "" for the default login.
func (a *app) currentAccount() string {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.account
}
