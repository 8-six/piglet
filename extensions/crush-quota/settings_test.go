package crushquota

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadDefaultsToNoNetwork(t *testing.T) {
	if q := readQuotaSettingsAt(filepath.Join(t.TempDir(), "missing.json")); q.Fetch || q.Interval() != 5*time.Minute {
		t.Errorf("defaults = %+v", q)
	}
}

func TestProviderSettings(t *testing.T) {
	for _, tt := range []struct {
		key      string
		provider string
	}{
		{"quotaAnthropic", "anthropic"},
		{"quotaOpenRouter", "openrouter"},
		{"quotaKimi", "kimi-coding"},
		{"quotaZai", "zai"},
		{"quotaSynthetic", "synthetic"},
		{"quotaGrok", "xai"},
		{"quotaOllama", "ollama-cloud"},
		{"quotaOpenCodeGo", "opencode-go"},
		{"quotaCommandCode", "commandcode"},
	} {
		t.Run(tt.key, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			if readQuotaSettingsAt(path).enabled(tt.provider) {
				t.Fatal("fetch enabled by default")
			}

			err := os.WriteFile(path, []byte(`{"`+tt.key+`":true}`), 0o600)
			if err != nil {
				t.Fatal(err)
			}

			if !readQuotaSettingsAt(path).enabled(tt.provider) {
				t.Fatal("fetch not enabled by setting")
			}
		})
	}
}

func TestReadAndFloorTheInterval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")

	err := os.WriteFile(path, []byte(`{"quotaFetch":true,"quotaMinutes":2,"other":1}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if q := readQuotaSettingsAt(path); !q.Fetch || q.Interval() != 2*time.Minute {
		t.Errorf("read = %+v", q)
	}

	err = os.WriteFile(path, []byte(`{"quotaFetch":true,"quotaMinutes":-5}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if q := readQuotaSettingsAt(path); q.Interval() < time.Minute {
		t.Errorf("interval %v is under the minimum", q.Interval())
	}
}

func TestEnablingOneProviderLeavesTheOthersOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	err := os.WriteFile(path, []byte(`{"quotaGrok":true}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	cfg := readQuotaSettingsAt(path)

	for _, src := range sources() {
		if got := cfg.enabled(src.id); got != (src.id == "xai") {
			t.Errorf("enabled(%s) = %v", src.id, got)
		}
	}

	if cfg.enabled("unknown") {
		t.Error("an unknown provider is enabled")
	}
}
