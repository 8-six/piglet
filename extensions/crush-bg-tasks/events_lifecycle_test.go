package crushbash

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-bg-tasks/internal/jobs"
)

func TestCleanupOldLogs(t *testing.T) {
	dir := t.TempDir()

	host, err := json.Marshal(map[string]string{"agentDir": dir})
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("PIG_EXT_HOST_INFO", string(host))

	root := filepath.Join(dir, "pig-crush", "bash")

	err = os.MkdirAll(root, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	old := filepath.Join(root, "old.log")

	recent := filepath.Join(root, "new.log")
	for _, path := range []string{old, recent} {
		err := os.WriteFile(path, []byte("x"), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	past := time.Now().Add(-25 * time.Hour)

	err = os.Chtimes(old, past, past)
	if err != nil {
		t.Fatal(err)
	}

	cleanupLogs()

	_, err = os.Stat(old)
	if !os.IsNotExist(err) {
		t.Fatalf("old log remains: %v", err)
	}

	_, err = os.Stat(recent)
	if err != nil {
		t.Fatal(err)
	}
}

func TestShutdownReapsJobs(t *testing.T) {
	r := jobs.New(10)

	job, err := r.Start(filepath.Join(t.TempDir(), "logs"), t.TempDir(), "exec sh -c 'sleep 30'", true)
	if err != nil {
		t.Fatal(err)
	}
	defer job.Stop(time.Millisecond)

	shutdownJobs(r)

	select {
	case <-job.Done():
	default:
		t.Fatal("job was not reaped")
	}
}
