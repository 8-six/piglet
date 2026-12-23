package jobs

import (
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// Job is a running or completed command.
type Job struct {
	ID, LogPath string
	cmd         *exec.Cmd
	done        chan struct{}
	mu          sync.Mutex
	code        int
	background  bool
	promoted    chan struct{}
	started     time.Time
	ended       time.Time
}

// Snapshot is a job's state at a point in time.
type Snapshot struct {
	ID, LogPath         string
	Running, Background bool
	ExitCode            int
	Started, Ended      time.Time
}

// PID is the process ID of the command's shell, which leads its process group.
func (j *Job) PID() int { return j.cmd.Process.Pid }

// Done closes when the command has been reaped and its log closed.
func (j *Job) Done() <-chan struct{} { return j.done }

// Promote marks a job for completion notification.
func (j *Job) Promote() bool {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.background || !j.ended.IsZero() {
		return false
	}

	j.background = true
	close(j.promoted)

	return true
}

// Promoted closes when a foreground command becomes a background job.
func (j *Job) Promoted() <-chan struct{} { return j.promoted }

// Snapshot returns a consistent view of the job.
func (j *Job) Snapshot() Snapshot {
	j.mu.Lock()
	defer j.mu.Unlock()

	return Snapshot{
		ID: j.ID, LogPath: j.LogPath, Running: j.ended.IsZero(), Background: j.background,
		ExitCode: j.code, Started: j.started, Ended: j.ended,
	}
}

// Stop sends SIGTERM to the process group, then SIGKILL if it has not exited after grace.
func (j *Job) Stop(grace time.Duration) {
	select {
	case <-j.done:
		return
	default:
	}

	_ = syscall.Kill(-j.cmd.Process.Pid, syscall.SIGTERM) // the process may have exited already
	select {
	case <-j.done:
	case <-time.After(grace):
		_ = syscall.Kill(-j.cmd.Process.Pid, syscall.SIGKILL) // the process may have exited already
	}
}
