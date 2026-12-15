package config

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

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

func read(t *testing.T, path string) string {
	t.Helper()

	//nolint:gosec // G304: the path comes from the session or the caller, not from untrusted input
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

func TestClaudeCodeSettings(t *testing.T) {
	t.Run("disables auto-memory by default", func(t *testing.T) {
		want := map[string]any{"autoMemoryEnabled": false}
		if got := ClaudeCodeSettings(nil); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}

		if got := ClaudeCodeSettings(&ProviderConfig{}); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("allows auto-memory to be enabled", func(t *testing.T) {
		got := ClaudeCodeSettings(&ProviderConfig{AutoMemoryEnabled: new(true)})
		if want := map[string]any{"autoMemoryEnabled": true}; !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
}

func TestLoad(t *testing.T) {
	t.Run("markStartupNoticeShown records today's date without dropping existing settings", func(t *testing.T) {
		agentDir := t.TempDir()
		path := GlobalConfigPath(agentDir)
		write(t, path, `{"askClaude":{"enabled":false},"provider":{"strictMcpConfig":false}}`)

		err := MarkStartupNoticeShown(agentDir, "2026-10-25")
		if err != nil {
			t.Fatal(err)
		}

		want := "{\n  \"askClaude\": {\n    \"enabled\": false\n  },\n  \"provider\": {\n    \"strictMcpConfig\": " +
			"false\n  },\n  \"startupNoticeShown\": \"2026-10-25\"\n}\n"
		if got := read(t, path); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}

		cfg := Load(agentDir)
		if cfg.StartupNoticeShown != "2026-10-25" || !datePattern.MatchString(cfg.StartupNoticeShown) {
			t.Fatalf("startupNoticeShown = %q", cfg.StartupNoticeShown)
		}

		if !reflect.DeepEqual(cfg.Provider, &ProviderConfig{StrictMcpConfig: new(false)}) {
			t.Fatalf("settings dropped: %+v", cfg)
		}
	})

	t.Run("markStartupNoticeShown leaves an unparseable config untouched", func(t *testing.T) {
		agentDir := t.TempDir()
		path := GlobalConfigPath(agentDir)
		malformed := `{ "askClaude": { "enabled": true }, }`
		write(t, path, malformed)

		err := MarkStartupNoticeShown(agentDir, "2026-10-25")
		if err != nil {
			t.Fatal(err)
		}

		if got := read(t, path); got != malformed {
			t.Fatalf("a typo must not cost the user their config: got %q", got)
		}
	})

	t.Run("markStartupNoticeShown creates the config when there is none", func(t *testing.T) {
		agentDir := t.TempDir()

		agentDir = filepath.Join(agentDir, "nested", "agent")
		if got := Load(agentDir).StartupNoticeShown; got != "" {
			t.Fatalf("got %q before marking", got)
		}

		err := MarkStartupNoticeShown(agentDir, "2026-10-25")
		if err != nil {
			t.Fatal(err)
		}

		if got := Load(agentDir).StartupNoticeShown; got != "2026-10-25" {
			t.Fatalf("got %q after marking", got)
		}
	})

	t.Run("resolves global config via the agent dir, not hardcoded ~/.pi/agent", func(t *testing.T) {
		agentDir := t.TempDir()
		write(t, filepath.Join(agentDir, "claude-bridge.json"), `{"provider":{"plan":"max"}}`)

		want := Config{Provider: &ProviderConfig{Plan: new("max")}}
		if got := Load(agentDir); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("invalid JSON counts as empty", func(t *testing.T) {
		agentDir := t.TempDir()
		write(t, GlobalConfigPath(agentDir), `{ "provider": { "plan": "pro" }, }`)

		got := Load(agentDir)
		if len(got.Problems) != 1 || !strings.HasPrefix(
			got.Problems[0], "claude-bridge: failed to parse "+GlobalConfigPath(agentDir)+": ",
		) {
			t.Fatalf("problems = %q", got.Problems)
		}

		got.Problems = nil

		want := Config{Provider: &ProviderConfig{}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("a project .pi/claude-bridge.json is not read (pi-claude-bridge #198)", func(t *testing.T) {
		agentDir := t.TempDir()
		write(t, filepath.Join(agentDir, "..", ".pi", "claude-bridge.json"), `{"provider":{"plan":"max"}}`)

		want := Config{Provider: &ProviderConfig{}}
		if got := Load(agentDir); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("missing files are not problems", func(t *testing.T) {
		if got := Load(t.TempDir()).Problems; got != nil {
			t.Fatalf("problems = %q", got)
		}
	})

	t.Run("keys match exactly, not case-insensitively", func(t *testing.T) {
		agentDir := t.TempDir()
		write(
			t,
			GlobalConfigPath(agentDir),
			`{"Provider":{"plan":"max"},"provider":{"Plan":"max","strictMcpConfig":true},"askClaude":{"ENABLED":true},`+
				`"StartupNoticeShown":"2026-10-25"}`,
		)

		want := Config{Provider: &ProviderConfig{StrictMcpConfig: new(true)}}
		if got := Load(agentDir); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("markStartupNoticeShown replaces an earlier date in place", func(t *testing.T) {
		agentDir := t.TempDir()
		path := GlobalConfigPath(agentDir)
		write(t, path, `{"startupNoticeShown":"2026-01-02","provider":{"plan":"max"}}`)

		err := MarkStartupNoticeShown(agentDir, "2026-10-25")
		if err != nil {
			t.Fatal(err)
		}

		want := "{\n  \"startupNoticeShown\": \"2026-10-25\",\n  \"provider\": {\n    \"plan\": \"max\"\n  }\n}\n"
		if got := read(t, path); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("a mistyped value keeps the file's other keys", func(t *testing.T) {
		agentDir := t.TempDir()
		write(
			t,
			GlobalConfigPath(agentDir),
			`{"provider":{"plan":"max","forceTwoHundredK":"claude-x"},"askClaude":{"enabled":"false"}}`,
		)

		want := Config{Provider: &ProviderConfig{Plan: new("max")}}
		if got := Load(agentDir); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}

func TestWebToolsAreOnByDefaultAndOffOnlyWhenAsked(t *testing.T) {
	var none *ProviderConfig
	for name, p := range map[string]*ProviderConfig{"nil": none, "unset": {}, "true": {WebTools: new(true)}} {
		if got := p.EnabledWebTools(); !reflect.DeepEqual(got, WebToolNames) {
			t.Errorf("%s: EnabledWebTools() = %#v", name, got)
		}
	}

	agentDir := t.TempDir()
	write(t, GlobalConfigPath(agentDir), `{"provider":{"webTools":false}}`)

	if got := Load(agentDir).Provider.EnabledWebTools(); len(got) != 0 {
		t.Fatalf("webTools false left tools on: %v", got)
	}

	write(t, GlobalConfigPath(agentDir), `{"provider":{"webTools":"no"}}`)

	if got := Load(agentDir).Provider.EnabledWebTools(); !reflect.DeepEqual(got, WebToolNames) {
		t.Fatalf("a mistyped webTools turned tools off: %v", got)
	}

	if WebToolNames["web_search"] != "WebSearch" || WebToolNames["web_fetch"] != "WebFetch" || len(WebToolNames) != 2 {
		t.Fatalf("WebToolNames = %v", WebToolNames)
	}
}

func TestSettingsFallBackToTheReferencesFileOnlyWhileClaudeJSONIsMissing(t *testing.T) {
	agentDir := t.TempDir()
	write(t, LegacyConfigPath(agentDir), `{"provider":{"plan":"max"}}`)

	if ReadPath(agentDir) != LegacyConfigPath(agentDir) || Load(agentDir).Provider.Plan == nil || *Load(
		agentDir,
	).Provider.Plan != "max" {
		t.Fatalf("with only the old file: path %q, config %+v", ReadPath(agentDir), Load(agentDir).Provider)
	}

	write(t, GlobalConfigPath(agentDir), `{"provider":{"plan":"pro"}}`)

	if ReadPath(agentDir) != GlobalConfigPath(agentDir) || *Load(agentDir).Provider.Plan != "pro" {
		t.Errorf("claude.json must win: path %q, plan %v", ReadPath(agentDir), *Load(agentDir).Provider.Plan)
	}

	if GlobalConfigPath(agentDir) != filepath.Join(agentDir, "pig-crush", "claude.json") {
		t.Errorf("global path = %q", GlobalConfigPath(agentDir))
	}
}

func TestMarkingTheNoticeWritesClaudeJSONAndCarriesTheOldKeysAlong(t *testing.T) {
	agentDir := t.TempDir()
	old := `{"provider":{"plan":"max"}}`
	write(t, LegacyConfigPath(agentDir), old)

	err := MarkStartupNoticeShown(agentDir, "2026-12-06")
	if err != nil {
		t.Fatal(err)
	}

	got := Load(agentDir)
	if got.StartupNoticeShown != "2026-12-06" || got.Provider.Plan == nil || *got.Provider.Plan != "max" {
		t.Errorf("config = %+v", got)
	}

	_, err = os.Stat(GlobalConfigPath(agentDir))
	if err != nil {
		t.Errorf("claude.json was not written: %v", err)
	}

	if data, _ := os.ReadFile(LegacyConfigPath(agentDir)); string(data) != old {
		t.Errorf("the old file changed: %s", data)
	}
}

func TestStateDirIsUnderPigCrushsFolder(t *testing.T) {
	if got := StateDir("/agent"); got != "/agent/pig-crush/claude" {
		t.Errorf("StateDir = %q", got)
	}
}
