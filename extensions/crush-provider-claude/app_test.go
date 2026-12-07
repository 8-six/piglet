package crushproviderclaude

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewAppOutsideAHostReadsNoFileAndSpawnsNothing(t *testing.T) {
	a := newApp()

	if a.agentDir != "" || a.accountsFile() != "" || a.accountsSource() != "" {
		t.Errorf("agent dir %q, accounts file %q, source %q", a.agentDir, a.accountsFile(), a.accountsSource())
	}

	if a.bridge == nil || a.config.Provider == nil {
		t.Errorf("bridge %v, provider config %v", a.bridge, a.config.Provider)
	}

	if a.config.Provider.Plan != nil {
		t.Errorf("a plan %q was detected without a host", *a.config.Provider.Plan)
	}
}

func TestAccountsFileIsClaudeJSONAndSourceFallsBackToTheReferencesFile(t *testing.T) {
	dir := t.TempDir()
	a := appIn(t, dir)
	file := filepath.Join(dir, "pig-crush", "claude.json")
	legacy := filepath.Join(dir, "claude-bridge.json")

	if a.accountsFile() != file || a.accountsSource() != file {
		t.Fatalf("with no file: file %q, source %q", a.accountsFile(), a.accountsSource())
	}

	err := os.WriteFile(legacy, []byte(`{}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if a.accountsFile() != file || a.accountsSource() != legacy {
		t.Fatalf("with the old file: file %q, source %q", a.accountsFile(), a.accountsSource())
	}

	err = os.MkdirAll(filepath.Dir(file), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(file, []byte(`{}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if a.accountsSource() != file {
		t.Errorf("claude.json exists but the source is %q", a.accountsSource())
	}
}
