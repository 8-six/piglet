package pigclaudeagent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestStartsOnClaude(t *testing.T) {
	for name, tt := range map[string]struct {
		settings string
		args     []string
		want     bool
	}{
		"no model picked":    {want: true},
		"another default":    {settings: `{"defaultProvider":"openai"}`},
		"a Claude default":   {settings: `{"defaultProvider":"claude"}`, want: true},
		"a Claude scope":     {settings: `{"defaultProvider":"openai","enabledModels":["claude/opus"]}`, want: true},
		"Anthropic's Claude": {settings: `{"defaultProvider":"anthropic","defaultModel":"claude-opus"}`},
		"a model argument":   {args: []string{"--model", "openai/gpt"}},
		"a Claude argument": {
			settings: `{"defaultProvider":"openai"}`, args: []string{"--model=claude/opus"}, want: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(t.TempDir())
			writeSettings(t, dir, tt.settings)

			if got := startsOnClaude(dir, tt.args); got != tt.want {
				t.Errorf("startsOnClaude() = %v, want %v", got, tt.want)
			}
		})
	}
}

// writeSettings writes PiG's settings file into dir.
func writeSettings(t *testing.T, dir, settings string) {
	t.Helper()

	err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(settings), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestOfferLater_RegistersTheProviderOnlyWithALogin(t *testing.T) {
	for name, tt := range map[string]struct {
		status string
		want   int
	}{
		"logged in":  {status: `{"loggedIn":true,"subscriptionType":"max"}`, want: 1},
		"logged out": {status: `{"loggedIn":false}`},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PIG_EXT_HOST_INFO", `{"agentDir":"`+dir+`","configDirName":".pig"}`)
			t.Setenv("PATH", filepath.Dir(*claudeSaying(t, tt.status).PathToClaudeCodeExecutable))
			writeSettings(t, dir, `{"defaultProvider":"openai"}`)

			a := newApp()
			if a.usable || a.login == nil {
				t.Fatalf("app = %+v; want a check after the start", a)
			}

			p := startPiG(t, dir, func(e *sdk.Extension) {
				e.OnSessionStart(offerLater(a))
				e.Command(ClaudeCommand, "", claudeWait(a))
			})
			p.emit("session_start", frame{})
			p.command("") // answers the calls of the check until it is done

			if got := len(p.called("registerProvider")); got != tt.want {
				t.Errorf("registered %d times, want %d", got, tt.want)
			}

			if tt.want > 0 && a.bridge.Plan() != "max" {
				t.Errorf("plan = %q", a.bridge.Plan())
			}
		})
	}
}

// claudeWait is a command that ends with the login check.
func claudeWait(a *app) func(sdk.Context, string) error {
	return func(sdk.Context, string) error {
		a.login.done.Wait()

		return nil
	}
}
