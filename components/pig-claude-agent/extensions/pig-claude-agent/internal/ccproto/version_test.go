package ccproto

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOlderThan_ComparesNumerically(t *testing.T) {
	for _, tt := range []struct {
		version, minimum string
		want             bool
	}{
		{"2.1.9", "2.1.10", true},
		{"2.2.0", "2.1.310", false},
		{"2.1.310 (Claude Code)", "2.1.310", false},
		{"junk", "2.1.310", false},
	} {
		if got := OlderThan(tt.version, tt.minimum); got != tt.want {
			t.Errorf("OlderThan(%q, %q) = %v", tt.version, tt.minimum, got)
		}
	}
}

func script(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "claude")

	//nolint:gosec // G306: the test runs it
	err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func TestVersion_ReadsTheLeadingSemver(t *testing.T) {
	got, err := Version(t.Context(), script(t, "echo '2.1.330 (Claude Code)'"))
	if err != nil || got != "2.1.330" {
		t.Errorf("Version = %q, %v", got, err)
	}

	for _, body := range []string{"echo nope", "exit 1"} {
		_, err = Version(t.Context(), script(t, body))
		if err == nil {
			t.Errorf("%q gave a version", body)
		}
	}
}

func TestSubscriptionTypeIn_PassesTheConfigDir(t *testing.T) {
	exe := script(t, `printf '{"subscriptionType":"%s"}' "$CLAUDE_CONFIG_DIR"; exit 1`)

	got, err := SubscriptionTypeIn(t.Context(), exe, "max")
	if err != nil || got != "max" {
		t.Errorf("type = %q, %v", got, err)
	}

	_, err = SubscriptionTypeIn(t.Context(), script(t, "echo nope"), "")
	if err == nil {
		t.Error("non-JSON output was accepted")
	}
}

func TestResolveExecutable_PrefersTheConfiguredPath(t *testing.T) {
	got, err := ResolveExecutable("/opt/claude")
	if err != nil || got != "/opt/claude" {
		t.Errorf("configured = %q, %v", got, err)
	}

	t.Setenv("PATH", t.TempDir())

	_, err = ResolveExecutable("")
	if err == nil {
		t.Error("claude was found on an empty PATH")
	}
}
