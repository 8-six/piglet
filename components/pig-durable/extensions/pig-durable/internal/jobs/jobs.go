// Package jobs runs commands in process groups and keeps their output in private, bounded logs.
package jobs

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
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

// Shell is what a command runs in. The zero value is "bash -c" with this process's environment.
type Shell struct {
	Path string
	Args []string
	Env  []string // added to the environment
}

// outputWait is how long a finished shell's output may stay open: a process it left behind holds it.
const outputWait = time.Second

// Start creates a private log and starts command in cwd in its own process group.
func (r *Registry) Start(dir, cwd, command string, background bool, shell Shell) (*Job, error) {
	var random [12]byte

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
	if shell.Path != "" {
		cmd = exec.Command(shell.Path, append(slices.Clone(shell.Args), command)...) //nolint:gosec,noctx // as above
	}

	cmd.Dir, cmd.WaitDelay = cwd, outputWait
	cmd.Env = append(cmd.Environ(), shell.Env...)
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
		code: -1, background: background, promoted: make(chan struct{}), started: time.Now(),
	}

	r.mu.Lock()
	r.jobs[id] = j
	r.mu.Unlock()

	go func() {
		// The exit status is read from the process state.
		if errors.Is(cmd.Wait(), exec.ErrWaitDelay) {
			_, _ = f.WriteString(leftRunning) // best effort
		}

		_ = f.Close() // nothing to do if close fails after the data is written

		j.mu.Lock()
		j.code, j.ended = cmd.ProcessState.ExitCode(), time.Now()
		j.mu.Unlock()
		close(j.done)
		r.prune()
	}()

	return j, nil
}

const leftRunning = "\n[A background process kept the output open and is still running; its later output is lost. " +
	"Use background: true for long-running commands.]\n"

// Get finds a job by ID.
func (r *Registry) Get(id string) (*Job, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	j, ok := r.jobs[id]

	return j, ok
}

// List returns the jobs currently retained, oldest first.
func (r *Registry) List() []*Job {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]*Job, 0, len(r.jobs))
	for _, j := range r.jobs {
		out = append(out, j)
	}

	slices.SortFunc(out, func(a, b *Job) int { return a.started.Compare(b.started) })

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
