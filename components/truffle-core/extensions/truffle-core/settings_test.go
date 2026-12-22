package trufflecore

import (
	"os"
	"testing"
	"time"
)

func TestReadSettings_DefaultsOnABrokenFile(t *testing.T) {
	t.Parallel()

	path := t.TempDir() + "/truffle/settings.json"

	err := writeSettings(path, settingsFile{GitSeconds: 9})
	if err != nil || readSettings(path).gitInterval() != 9*time.Second {
		t.Fatalf("round trip: %v", err)
	}

	err = os.WriteFile(path, []byte("{"), settingsMode)
	if err != nil || readSettings(path).gitInterval() != defaultGit*time.Second {
		t.Errorf("broken file: %v", err)
	}
}
