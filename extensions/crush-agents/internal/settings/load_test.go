package settings_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/settings"
)

func TestSettingsMerge(t *testing.T) {
	agentDir, cwd := t.TempDir(), t.TempDir()
	_ = os.MkdirAll(filepath.Dir(settings.GlobalPath(agentDir)), 0o750)
	_ = os.WriteFile(settings.GlobalPath(agentDir), []byte(`{
  "defaultMode": "plan",
  "subagents": {"maxConcurrent": 2},
  "permission": {"bash": {"npm test*": "deny"}}
}`), 0o600)
	_ = os.MkdirAll(filepath.Join(cwd, ".pi"), 0o750)
	_ = os.WriteFile(filepath.Join(cwd, ".pi", settings.ProjectFile), []byte(`{
  "worktrees": {"enabled": false},
  "permission": {"bash": {"npm test*": "allow"}}
}`), 0o600)

	s, err := settings.Load(settings.Paths(agentDir, cwd)...)
	if err != nil {
		t.Fatal(err)
	}

	if s.DefaultMode != "plan" || s.Subagents.MaxConcurrent != 2 || s.Subagents.GraceTurns != 3 ||
		s.WorktreesEnabled() || !s.BackgroundByDefault() {
		t.Fatalf("unexpected settings: %+v", s)
	}

	if got := s.Permission.Evaluate("bash", map[string]any{"command": "npm test"}).Action; got != permission.Allow {
		t.Errorf("project rule should win: %s", got)
	}

	if got := s.Permission.Evaluate("bash", map[string]any{"command": "git push -f"}).Action; got != permission.Allow {
		t.Errorf("no default rules expected: %s", got)
	}
}

func TestSettingsDefaultsAndErrors(t *testing.T) {
	s, err := settings.Load()
	if err != nil || !s.WorktreesEnabled() || s.DefaultMode != "" || len(s.Permission.Rules) != 0 || s.CycleKey == "" {
		t.Fatalf("%+v %v", s, err)
	}

	bad := filepath.Join(t.TempDir(), settings.ProjectFile)
	_ = os.WriteFile(bad, []byte(`{"permission": {"bash": "sometimes"}}`), 0o600)

	_, err = settings.Load(bad)
	if err == nil {
		t.Error("expected an error for a bad action")
	}
}

func TestProjectPathIsInTheWorkspaceDotPi(t *testing.T) {
	if got := settings.ProjectPath("/work"); got != "/work/.pi/crush-agents.json" {
		t.Errorf("ProjectPath = %q", got)
	}
}
