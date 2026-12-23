package background

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/appdir"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/jobs"
)

// logRoot is where the jobs of every session log.
func logRoot(agentDir string) string {
	return filepath.Join(appdir.State(agentDir, "pig-background"), "bash")
}

// cleanupLogs removes job logs older than a day from the extension's log directory.
func cleanupLogs() {
	dir, err := sdk.AgentDir()
	if err != nil {
		return
	}

	root := logRoot(dir)
	cutoff := time.Now().Add(-24 * time.Hour)
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error { // cleanup is best effort
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(entry.Name(), ".log") {
			return nil
		}

		info, err := entry.Info()
		if err == nil && info.Mode().IsRegular() && info.ModTime().Before(cutoff) {
			_ = os.Remove(path) //nolint:gosec // Only old regular logs inside the private log root are removed.
		}

		return nil
	})
}

const stopGrace = time.Second

// shutdownJobs stops all jobs, so no process is left behind, and returns how many were running.
func shutdownJobs(r *jobs.Registry) (stopped int) {
	const shutdownWait = 2 * time.Second

	deadline := time.NewTimer(shutdownWait)
	defer deadline.Stop()

	var running []*jobs.Job

	for _, job := range r.List() {
		if job.Snapshot().Running {
			running = append(running, job)
			go job.Stop(stopGrace)
		}
	}

	for _, job := range running {
		select {
		case <-job.Done():
		case <-deadline.C:
			return len(running)
		}
	}

	return len(running)
}
