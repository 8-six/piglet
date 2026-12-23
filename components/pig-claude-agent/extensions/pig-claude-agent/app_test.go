package pigclaudeagent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/config"
)

func TestApp_AccountFilesFollowTheAgentDirectory(t *testing.T) {
	none := &app{}
	if none.accountsFile() != "" || none.accountsSource() != "" {
		t.Error("no agent directory, yet a file")
	}

	a := testApp(t)
	if a.accountsFile() != config.GlobalConfigPath(a.agentDir) || a.accountsSource() == "" {
		t.Errorf("files = %q, %q", a.accountsFile(), a.accountsSource())
	}

	a.setAccount("x")

	if a.currentAccount() != "x" {
		t.Error("the account is not remembered")
	}
}

func TestNewApp_UsesTheConfiguredPlan(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PIG_CODING_AGENT_DIR", dir)
	t.Setenv("PI_CODING_AGENT_DIR", dir)
	t.Setenv("PATH", t.TempDir()) // no claude CLI: detection finds nothing

	a := newApp()
	if a.bridge == nil || a.config.Provider == nil {
		t.Fatalf("app = %+v", a)
	}

	cfg := a.provider(a.config.Provider)
	if cfg["api"] != ProviderID || cfg["streamSimple"] == nil {
		t.Errorf("provider = %v", cfg)
	}
}

func TestNewApp_OffersModelsOnlyWithALogin(t *testing.T) {
	for name, tt := range map[string]struct {
		status, profiles string // "" for no Claude Code; claude.json's accounts
		want             bool
	}{
		"not installed":        {},
		"logged out":           {status: `{"loggedIn":false}`},
		"logged in":            {status: `{"loggedIn":true,"subscriptionType":"max"}`, want: true},
		"an API key":           {status: `{"loggedIn":true}`, want: true},
		"an unreadable answer": {status: "oops", want: true},
		"logged out, with an account profile": {
			status: `{"loggedIn":false}`, profiles: `{"accounts":{"profiles":{"work":"~/.claude-work"}}}`, want: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir, bin := t.TempDir(), t.TempDir()
			t.Setenv("PIG_EXT_HOST_INFO", `{"agentDir":"`+dir+`","configDirName":".pig"}`)

			if tt.status != "" {
				bin = filepath.Dir(*claudeSaying(t, tt.status).PathToClaudeCodeExecutable)
			}

			t.Setenv("PATH", bin)

			if tt.profiles != "" {
				path := config.GlobalConfigPath(dir)
				_ = os.MkdirAll(filepath.Dir(path), 0o700)

				err := os.WriteFile(path, []byte(tt.profiles), 0o600)
				if err != nil {
					t.Fatal(err)
				}
			}

			if got := newApp().usable; got != tt.want {
				t.Errorf("usable = %v, want %v", got, tt.want)
			}
		})
	}
}
