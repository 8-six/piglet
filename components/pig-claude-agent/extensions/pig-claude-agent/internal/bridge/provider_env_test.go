package bridge

import (
	"slices"
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
)

func TestProviderEnv_RefusesSessionStorageVars(t *testing.T) {
	got, err := providerEnv(map[string]any{"env": map[string]any{"B": "2", "A": "1"}})
	if err != nil || !slices.Equal(got, []string{"A=1", "B=2"}) {
		t.Errorf("env = %v, %v", got, err)
	}

	for _, name := range []string{"HOME", "claude_config_dir"} {
		_, err = providerEnv(map[string]any{"env": map[string]any{name: "x"}})
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestBridge_ResolveExecutableReportsAMissingCLI(t *testing.T) {
	missing := t.TempDir() + "/claude"
	b := New(Deps{AgentDir: t.TempDir(), Config: config.Config{
		Provider: &config.ProviderConfig{PathToClaudeCodeExecutable: &missing},
	}})
	host := &fakeHost{}

	_, err := b.resolveExecutable(t.Context(), host)
	if err == nil || len(host.notices) != 1 {
		t.Errorf("err = %v, notices %v", err, host.notices)
	}
}
