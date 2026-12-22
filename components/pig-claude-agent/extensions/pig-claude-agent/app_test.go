package pigclaudeagent

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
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

	cfg := a.provider()
	if cfg["api"] != ProviderID || cfg["streamSimple"] == nil {
		t.Errorf("provider = %v", cfg)
	}
}
