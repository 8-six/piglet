// Package jobs runs commands in process groups and keeps their output in private, bounded logs.
package jobs

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// The glyphs this package draws, matching the frontend's style/glyphs.go: an extension cannot import the frontend, so
// it keeps its own copy of the tokens it uses.
const (
	glyphEllipsis = "…" // output left out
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

const (
	logCap         = 64 << 20
	privateDirMode = 0o700
	privateLogMode = 0o600
)

var (
	errUnsafeLog       = errors.New("log is not a regular file owned by the current user")
	errUnsafeDirectory = errors.New("log directory must be owned by the current user and have mode 0700")
)

type limitedWriter struct {
	mu         sync.Mutex
	file       *os.File
	remaining  int
	tail       []byte
	truncated  bool
	tailOffset int64
}

const (
	retainedTail     = 32 << 10
	retainedHead     = 1 << 20
	truncationMarker = "\n" + glyphEllipsis + " output truncated " + glyphEllipsis + "\n"
)

func (w *limitedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	n := len(p)

	w.tail = append(w.tail, p...)
	if len(w.tail) > retainedTail {
		w.tail = append([]byte(nil), w.tail[len(w.tail)-retainedTail:]...)
	}

	if !w.truncated && n <= w.remaining {
		written, err := w.file.Write(p)
		w.remaining -= written

		return written, err
	}

	if !w.truncated {
		w.truncated = true

		head := min(int64(retainedHead), int64(logCap-w.remaining))

		err := w.file.Truncate(head)
		if err != nil {
			return 0, err
		}

		_, err = w.file.Seek(head, io.SeekStart)
		if err != nil {
			return 0, err
		}

		_, err = w.file.WriteString(truncationMarker)
		if err != nil {
			return 0, err
		}

		w.tailOffset = head + int64(len(truncationMarker))
	}

	_, err := w.file.WriteAt(w.tail, w.tailOffset)
	if err != nil {
		return 0, err
	}

	err = w.file.Truncate(w.tailOffset + int64(len(w.tail)))
	if err != nil {
		return 0, err
	}

	return n, nil
}

// Tail returns at most n bytes of a job's output, with a marker when earlier output was omitted.
func Tail(path string, n int64) (string, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", fmt.Errorf("open log: %w", err)
	}

	f := os.NewFile(uintptr(fd), path)
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("stat log: %w", err)
	}

	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() || int(stat.Uid) != os.Getuid() {
		return "", errUnsafeLog
	}

	start := max(info.Size()-n, 0)

	buf := make([]byte, info.Size()-start)

	_, err = f.ReadAt(buf, start)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read log: %w", err)
	}

	if start == 0 {
		return string(buf), nil
	}

	text := string(buf)
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[i+1:]
	}

	return fmt.Sprintf("[... %d earlier bytes in the log]\n%s", start, text), nil
}

// createLog walks the absolute path with O_NOFOLLOW, including every existing directory component.
func createLog(dir, name string) (*os.File, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve log directory: %w", err)
	}

	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open root: %w", err)
	}

	defer func() { _ = syscall.Close(fd) }()

	for part := range strings.SplitSeq(strings.TrimPrefix(abs, "/"), "/") {
		if part == "" {
			continue
		}

		flags := syscall.O_RDONLY | syscall.O_DIRECTORY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC

		next, openErr := syscall.Openat(fd, part, flags, 0)
		if errors.Is(openErr, syscall.ENOENT) {
			mkdirErr := syscall.Mkdirat(fd, part, privateDirMode)
			if mkdirErr != nil && !errors.Is(mkdirErr, syscall.EEXIST) {
				return nil, fmt.Errorf("create log directory: %w", mkdirErr)
			}

			next, openErr = syscall.Openat(fd, part, flags, 0)
		}

		if openErr != nil {
			return nil, fmt.Errorf("open log directory: %w", openErr)
		}

		_ = syscall.Close(fd) // nothing to do if closing a descriptor fails
		fd = next
	}

	err = checkDirectory(fd)
	if err != nil {
		return nil, err
	}

	flags := syscall.O_CREAT | syscall.O_EXCL | syscall.O_WRONLY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC

	logFD, err := syscall.Openat(fd, name, flags, privateLogMode)
	if err != nil {
		return nil, fmt.Errorf("create log: %w", err)
	}

	return os.NewFile(uintptr(logFD), name), nil
}

func checkDirectory(fd int) error {
	var stat syscall.Stat_t

	err := syscall.Fstat(fd, &stat)
	if err != nil {
		return fmt.Errorf("stat log directory: %w", err)
	}

	if int(stat.Uid) != os.Getuid() || stat.Mode&0o7777 != privateDirMode {
		return errUnsafeDirectory
	}

	return nil
}
