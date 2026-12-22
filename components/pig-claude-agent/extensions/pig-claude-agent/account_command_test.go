package pigclaudeagent

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/accounts"
)

func TestAccountCommand_AddSwitchRemove(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	a := testApp(t)
	p := servedCommand(t, a)

	run := func(args, notice string) {
		t.Helper()

		if failure := p.command(args); failure != "" || !strings.Contains(p.lastNotice(), notice) {
			t.Fatalf("%q = %q, notice %q, want %q", args, failure, p.lastNotice(), notice)
		}
	}

	run("account", "No Claude accounts yet")
	run("add work", "CLAUDE_CONFIG_DIR=~/.claude-work")

	_, err := os.Stat(filepath.Join(home, ".claude-work"))
	if err != nil {
		t.Errorf("the account directory: %v", err)
	}

	run("account", "Claude accounts: work, (default)")
	run("account work", "from the next new session")
	run("account (default) now", "This session now uses the default login")
	run("account work now", "This session now uses work")

	if a.currentAccount() != "work" {
		t.Errorf("account = %q", a.currentAccount())
	}

	run("remove work", "Removed work")

	cfg, err := accounts.Load(a.accountsSource())
	if err != nil || len(cfg.Profiles) != 0 {
		t.Errorf("profiles = %v, %v", cfg.Profiles, err)
	}
}

func TestAccountCommand_NeedsTheAgentDirectory(t *testing.T) {
	a := &app{}

	for _, run := range []func(*app, sdk.Context, string) error{accountCommand, addAccount, removeAccount} {
		err := run(a, sdk.Context{}, "x")
		if !errors.Is(err, errNoHost) {
			t.Errorf("err = %v", err)
		}
	}

	if wrapPick(nil) != nil || !errors.Is(wrapPick(errNoHost), errNoHost) {
		t.Error("wrapPick loses the cause")
	}
}

func TestAccount_SessionStartAdoptsTheWorkspaceAccount(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	a := testApp(t)
	cwd := t.TempDir()

	err := accounts.AddProfile(a.accountsSource(), a.accountsFile(), "work", "~/.claude-work")
	if err == nil {
		err = accounts.SetWorkspace(a.accountsSource(), a.accountsFile(), cwd, "work")
	}

	if err != nil {
		t.Fatal(err)
	}

	p := startPiG(t, cwd, func(e *sdk.Extension) { e.OnEvent(sdk.EventSessionStart, account(a)) })
	p.results["getSessionId"] = "pi-1"
	p.results["getBranch"] = []any{}
	p.emit(sdk.EventSessionStart, frame{})

	if a.currentAccount() != "work" {
		t.Errorf("account = %q; calls %v", a.currentAccount(), p.calls)
	}
}
