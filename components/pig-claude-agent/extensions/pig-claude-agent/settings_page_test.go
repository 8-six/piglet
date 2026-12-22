package pigclaudeagent

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/accounts"
)

func TestSettingsPage_AddsTheAccountGroupWithProfiles(t *testing.T) {
	a := testApp(t)
	t.Setenv("HOME", t.TempDir())

	plain := settingsPage(a.accountsFile(), a.accountsSource())
	if len(plain.Groups) != 2 || plain.File != a.accountsFile() {
		t.Fatalf("page = %+v", plain)
	}

	err := accounts.AddProfile(a.accountsSource(), a.accountsFile(), "work", "~/.claude-work")
	if err != nil {
		t.Fatal(err)
	}

	page := settingsPage(a.accountsFile(), a.accountsSource())
	if len(page.Groups) != 3 || page.Groups[0].Fields[0].Key != "accounts.default" ||
		!strings.Contains(page.Groups[0].Fields[0].Help, "work") {
		t.Errorf("page = %+v", page.Groups)
	}
}
