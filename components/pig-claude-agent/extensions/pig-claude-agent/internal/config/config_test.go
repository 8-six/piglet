package config

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, []byte(body), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestReadPath_PrefersGlobalThenLegacy(t *testing.T) {
	dir := t.TempDir()

	if got := ReadPath(dir); got != GlobalConfigPath(dir) {
		t.Errorf("with no file = %q", got)
	}

	write(t, LegacyConfigPath(dir), "{}")

	if got := ReadPath(dir); got != LegacyConfigPath(dir) {
		t.Errorf("with only the legacy file = %q", got)
	}

	write(t, GlobalConfigPath(dir), "{}")

	if got := ReadPath(dir); got != GlobalConfigPath(dir) {
		t.Errorf("with both = %q", got)
	}
}

func TestLoad_ReportsAProblemForBrokenJSON(t *testing.T) {
	dir := t.TempDir()

	cfg := Load(dir)
	if cfg.Provider == nil || len(cfg.Problems) != 0 {
		t.Errorf("missing file = %+v", cfg)
	}

	write(t, GlobalConfigPath(dir), "{nope")

	cfg = Load(dir)
	if cfg.Provider == nil || len(cfg.Problems) != 1 {
		t.Errorf("broken file = %+v", cfg)
	}
}

func TestClaudeCodeSettings_AutoMemoryOffUnlessSet(t *testing.T) {
	on := true

	for _, tt := range []struct {
		provider *ProviderConfig
		want     bool
	}{{nil, false}, {&ProviderConfig{}, false}, {&ProviderConfig{AutoMemoryEnabled: &on}, true}} {
		if got := ClaudeCodeSettings(tt.provider)["autoMemoryEnabled"]; got != tt.want {
			t.Errorf("settings(%+v) = %v", tt.provider, got)
		}
	}
}

func TestDebugLogPath_EnvOverridesTheStateDir(t *testing.T) {
	t.Setenv("CLAUDE_BRIDGE_DEBUG_PATH", "")

	if got, want := DebugLogPath("/agent"), "/agent/pig-claude-agent/claude/debug.log"; got != want {
		t.Errorf("default = %q", got)
	}

	if got, want := DiagLogPath("/agent"), "/agent/pig-claude-agent/claude/diag.log"; got != want {
		t.Errorf("diag = %q", got)
	}

	t.Setenv("CLAUDE_BRIDGE_DEBUG_PATH", "/tmp/x/d.log")

	if got := CLIDebugLogDir("/agent"); got != "/tmp/x/cc-cli-logs" {
		t.Errorf("CLI log dir = %q", got)
	}
}
