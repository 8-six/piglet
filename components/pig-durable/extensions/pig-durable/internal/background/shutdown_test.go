package background

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/pig-durable/internal/pigmock"
)

func TestCleanupLogs_RemovesOnlyOldLogs(t *testing.T) {
	agentDir := pigmock.AgentDir(t)
	dir := filepath.Join(agentDir, "pig-background", "bash", "s")

	err := os.MkdirAll(dir, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	old := time.Now().Add(-48 * time.Hour)

	for _, name := range []string{"old.log", "new.log", "old.txt"} {
		path := filepath.Join(dir, name)

		err = os.WriteFile(path, nil, 0o600)
		if err == nil && name != "new.log" {
			err = os.Chtimes(path, old, old)
		}

		if err != nil {
			t.Fatal(err)
		}
	}

	cleanupLogs()

	left, err := os.ReadDir(dir)
	if err != nil || len(left) != 2 || left[0].Name() != "new.log" {
		t.Errorf("left = %v, %v", left, err)
	}
}
