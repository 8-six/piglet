package trufflequota

import (
	"os"
	"testing"
)

func TestReadQuotaSettingsAt_DefaultsToNoNetwork(t *testing.T) {
	t.Parallel()

	path := t.TempDir() + "/settings.json"
	if readQuotaSettingsAt(path) != (quotaSettings{}) {
		t.Error("a missing file turns nothing on")
	}

	err := os.WriteFile(path, []byte(`{"quotaKimi":true}`), 0o600)
	if err != nil || !readQuotaSettingsAt(path).Kimi {
		t.Errorf("settings: %v", err)
	}
}
