// Package jobs runs commands in process groups and keeps their output in private, bounded logs.
package jobs

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"
)

// Registry keeps running jobs and a bounded number of completed jobs.
type Registry struct {
	mu   sync.Mutex
	jobs map[string]*Job
	keep int
}

// New returns an empty registry retaining up to keep completed jobs.
func New(keep int) *Registry {
	return &Registry{jobs: make(map[string]*Job), keep: max(keep, 0)}
}

// SetKeep changes how many finished jobs the registry retains.
func (r *Registry) SetKeep(keep int) {
	r.mu.Lock()
	r.keep = max(keep, 0)
	r.mu.Unlock()
	r.prune()
}

// Job is a running or completed command.
type Job struct {
	ID, LogPath string
	cmd         *exec.Cmd
	done        chan struct{}
	mu          sync.Mutex
	code        int
	background  bool
	promoted    chan struct{}
	ended       time.Time
}

// Snapshot is a job's state at a point in time.
type Snapshot struct {
	ID, LogPath         string
	Running, Background bool
	ExitCode            int
	Ended               time.Time
}

// Start creates a private log and starts command in cwd in its own process group.
func (r *Registry) Start(dir, cwd, command string, background bool) (*Job, error) {
	var random [16]byte

	_, err := rand.Read(random[:])
	if err != nil {
		return nil, fmt.Errorf("generate job ID: %w", err)
	}

	id := hex.EncodeToString(random[:])

	f, err := createLog(dir, id+".log")
	if err != nil {
		return nil, err
	}

	//nolint:gosec,noctx // Commands are requested by the caller and outlive foreground calls when promoted.
	cmd := exec.Command("bash", "-c", command)
	cmd.Dir = cwd
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	w := &limitedWriter{file: f, remaining: logCap}

	cmd.Stdout, cmd.Stderr = w, w

	err = cmd.Start()
	if err != nil {
		_ = f.Close() // nothing to do if close fails after the data is written

		return nil, fmt.Errorf("start command: %w", err)
	}

	j := &Job{
		ID: id, LogPath: filepath.Join(dir, id+".log"), cmd: cmd, done: make(chan struct{}),
		code: -1, background: background, promoted: make(chan struct{}),
	}

	r.mu.Lock()
	r.jobs[id] = j
	r.mu.Unlock()

	go func() {
		_ = cmd.Wait() // the exit status is read from the process state
		_ = f.Close()  // nothing to do if close fails after the data is written

		j.mu.Lock()
		j.code, j.ended = cmd.ProcessState.ExitCode(), time.Now()
		j.mu.Unlock()
		close(j.done)
		r.prune()
	}()

	return j, nil
}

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
		ExitCode: j.code, Ended: j.ended,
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

// Get finds a job by ID.
func (r *Registry) Get(id string) (*Job, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	j, ok := r.jobs[id]

	return j, ok
}

// List returns the jobs currently retained.
func (r *Registry) List() []*Job {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]*Job, 0, len(r.jobs))
	for _, j := range r.jobs {
		out = append(out, j)
	}

	return out
}

func (r *Registry) prune() {
	r.mu.Lock()
	defer r.mu.Unlock()

	var finished []*Job

	for _, j := range r.jobs {
		if !j.Snapshot().Running {
			finished = append(finished, j)
		}
	}

	slices.SortFunc(finished, func(a, b *Job) int { return a.Snapshot().Ended.Compare(b.Snapshot().Ended) })

	for _, j := range finished[:max(len(finished)-r.keep, 0)] {
		delete(r.jobs, j.ID)
	}
}
