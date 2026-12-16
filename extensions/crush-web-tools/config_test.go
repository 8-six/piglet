package crushwebtools

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-web-tools/internal/search"
)

const (
	testOpenAI = "openai"
	testBrave  = "brave"
)

type resolveCase struct {
	name    string
	cfg     config
	prov    string
	want    resolved
	wantErr error
}

func TestResolveDefaultsAndOverrides(t *testing.T) {
	cases := append(resolveGlobalCases(), resolveProviderCases()...)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { checkResolve(t, tc) })
	}
}

func resolveGlobalCases() []resolveCase {
	return []resolveCase{
		{
			name: "global off makes no network call", cfg: config{}, prov: testOpenAI,
			want: resolved{Provider: testOpenAI, Mode: modeAuto, Backend: testBrave, MaxResults: 5},
		},
		{
			name: "claude native default stays visible without global switch", cfg: config{}, prov: claudeProvider,
			want: resolved{Provider: claudeProvider, Mode: modeAuto, Backend: testBrave, MaxResults: 5, Enabled: true},
		},
		{
			name: "global enabled applies to unknown provider",
			cfg:  config{Enabled: true, Backend: "jina", MaxResults: 9}, prov: "unknown-provider",
			want: resolved{
				Provider: "unknown-provider", Enabled: true, BackendAllowed: true, Mode: modeAuto, Backend: "jina",
				MaxResults: 9,
			},
		},
		{
			name: "mode off hides claude default",
			cfg:  config{Providers: map[string]providerConfig{claudeProvider: {Mode: modeOff}}},
			prov: claudeProvider,
			want: resolved{Provider: claudeProvider, Mode: modeOff, Backend: testBrave, MaxResults: 5},
		},
	}
}

func resolveProviderCases() []resolveCase {
	off, on := false, true

	return []resolveCase{
		{
			name: "provider override wins",
			cfg: config{
				Enabled: true, Backend: testBrave, MaxResults: 5,
				Providers: map[string]providerConfig{testOpenAI: {
					Mode: modeBackend, Backend: "searxng", MaxResults: 12, SearXNGURL: "http://127.0.0.1:8080",
				}},
			},
			prov: testOpenAI,
			want: resolved{
				Provider: testOpenAI, Enabled: true, BackendAllowed: true, Mode: modeBackend, Backend: "searxng",
				MaxResults: 12, SearXNGURL: "http://127.0.0.1:8080",
			},
		},
		{
			name: "provider enable overrides global off",
			cfg:  config{Providers: map[string]providerConfig{testOpenAI: {Enabled: &on}}}, prov: testOpenAI,
			want: resolved{
				Provider: testOpenAI, Enabled: true, BackendAllowed: true, Mode: modeAuto, Backend: testBrave,
				MaxResults: 5,
			},
		},
		{
			name: "provider disable overrides global on",
			cfg:  config{Enabled: true, Providers: map[string]providerConfig{testOpenAI: {Enabled: &off}}},
			prov: testOpenAI, want: resolved{Provider: testOpenAI, Mode: modeAuto, Backend: testBrave, MaxResults: 5},
		},
		{
			name: "unknown mode is rejected",
			cfg:  config{Providers: map[string]providerConfig{testOpenAI: {Mode: "native"}}},
			prov: testOpenAI, wantErr: ErrBadMode,
		},
		{
			name: "unknown backend is rejected",
			cfg:  config{Providers: map[string]providerConfig{testOpenAI: {Backend: "nope"}}},
			prov: testOpenAI, wantErr: search.ErrBackend,
		},
		{
			name: "bad searxng url is rejected",
			cfg:  config{Providers: map[string]providerConfig{testOpenAI: {SearXNGURL: "ftp://example.com"}}},
			prov: testOpenAI, wantErr: ErrBadEndpoint,
		},
	}
}

func checkResolve(t *testing.T, tc resolveCase) {
	t.Helper()

	got, err := tc.cfg.resolve(tc.prov)
	if tc.wantErr != nil {
		if !errors.Is(err, tc.wantErr) {
			t.Fatalf("resolve() = %+v, error %v; want %v", got, err, tc.wantErr)
		}

		return
	}

	if err != nil {
		t.Fatalf("resolve() error = %v", err)
	}

	if got != tc.want {
		t.Fatalf("resolve() = %+v\nwant %+v", got, tc.want)
	}
}

func TestSettingsPageListsProviderRows(t *testing.T) {
	page := settingsPage("/tmp/web-tools.json")

	if page.ID != "crush-web-tools" || page.Title != "Web Tools" {
		t.Fatalf("page = %+v", page)
	}

	keys := map[string]bool{}

	for _, group := range page.Groups {
		for _, field := range group.Fields {
			keys[field.Key] = true
		}
	}

	for _, provider := range pageProviders {
		for _, suffix := range []string{"enabled", "mode", "backend", "maxResults", "searxngUrl"} {
			key := "providers." + provider + "." + suffix
			if !keys[key] {
				t.Errorf("missing settings row %s", key)
			}
		}
	}
}

func TestLoadConfigMalformedIsZeroAndNewFieldsDecode(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")

	err := os.WriteFile(bad, []byte("{"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if got := loadConfig(bad); got.Enabled || got.Backend != "" || len(got.Providers) != 0 {
		t.Fatalf("loadConfig(malformed) = %+v", got)
	}

	good := filepath.Join(dir, "web-tools.json")

	err = os.WriteFile(good, []byte(`{"enabled":true,"providers":{"custom":{"mode":"backend","enabled":false}}}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	got := loadConfig(good)

	p := got.Providers["custom"]
	if !got.Enabled || p.Mode != modeBackend || p.Enabled == nil || *p.Enabled {
		t.Fatalf("loadConfig() = %+v", got)
	}
}
