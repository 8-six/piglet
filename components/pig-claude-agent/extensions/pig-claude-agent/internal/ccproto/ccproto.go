// Package ccproto builds the pure parts of the Claude Code process client: executable resolution, argv, environment and
// the initialize frame.
package ccproto

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// sdkVersion is the Node Agent SDK version whose behaviour is mirrored.
const sdkVersion = "0.3.310"

// CloseGrace is how long Close waits after ending stdin before SIGTERM; KillGrace is the wait before SIGKILL.
var (
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	CloseGrace = 2 * time.Second
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	KillGrace = 5 * time.Second
	// DrainGrace bounds how long the pipes may stay open after the child exits (a grandchild can inherit them).
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	DrainGrace = 200 * time.Millisecond
)

const stderrTailChars = 2048

// Handlers are the consumer callbacks; both are optional.
type Handlers struct {
	OnMcpMessage func(ctx context.Context, serverName string, message json.RawMessage) (json.RawMessage, bool, error)
	OnStderr     func(chunk string)
}

// Client is the process surface the bridge consumes.
type Client interface {
	Frames() <-chan json.RawMessage
	WriteUser(msg UserMessage) error
	EndInput() error
	Interrupt(ctx context.Context) (json.RawMessage, error)
	Usage(ctx context.Context) (json.RawMessage, error)
	Close(ctx context.Context) error
	Wait() error
	StderrTail() string
	Done() <-chan struct{}
}

// Spawn is the injection point the bridge uses to start a Client.
//
//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var Spawn = func(ctx context.Context, o Options, h Handlers) (Client, error) { return Start(ctx, o, h) }

var (
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	trackedMu sync.Mutex
	// tracked maps each running child to the Options.Owner that started it.
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	tracked = map[*Process]any{}
)

// ShutdownOwner kills the children started with Options.Owner == owner.
func ShutdownOwner(owner any) {
	if owner == nil {
		return
	}

	trackedMu.Lock()
	defer trackedMu.Unlock()

	for p, o := range tracked {
		if o == owner {
			_ = p.cmd.Process.Kill() // the process may have exited already
		}
	}
}

// Process is one running Claude Code child.
type Process struct {
	cmd      *exec.Cmd
	handlers Handlers

	wmu        sync.Mutex // serializes stdin writes; held across a blocked Write, so never taken by Close
	fmu        sync.Mutex // guards stdinEnded, closed; never held across I/O
	stdin      io.WriteCloser
	stdout     io.ReadCloser
	stderr     io.ReadCloser
	stdinEnded bool
	closed     bool

	mu           sync.Mutex // guards pending, inflight, stopping, stdoutClosed, tail, waitErr
	pending      map[string]chan controlResult
	inflight     map[string]context.CancelFunc
	stdoutClosed bool
	stopping     bool // set by cancelAll; no control request starts after it
	tail         []rune
	waitErr      error

	qmu       sync.Mutex // guards queue, eof
	queue     []json.RawMessage
	eof       bool
	wake      chan struct{}
	frames    chan json.RawMessage
	abandon   chan struct{}
	abandonMu sync.Once
	closeOnce sync.Once

	stdoutDone, stderrDone chan struct{}
	done                   chan struct{}
}

// Start spawns the child, writes initialize first and returns once its response arrives.
func Start(ctx context.Context, o Options, h Handlers) (*Process, error) { //nolint:funlen // port of the reference
	name, args, err := commandLine(o.Executable, BuildArgs(o)...)
	if err != nil {
		return nil, err
	}

	//nolint:gosec,noctx // G204: the executable is the configured Claude Code CLI; the process runs to completion
	cmd := exec.Command(name, args...)
	cmd.Dir = o.Cwd
	cmd.Env = BuildEnv(os.Environ(), o)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("claude stdin: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("claude stdout: %w", err)
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("claude stderr: %w", err)
	}

	err = cmd.Start()
	if err != nil {
		return nil, fmt.Errorf("spawn %s: %w", o.Executable, err)
	}

	p := &Process{
		cmd: cmd, handlers: h, stdin: stdin, stdout: stdout, stderr: stderr,
		pending: map[string]chan controlResult{}, inflight: map[string]context.CancelFunc{},
		wake: make(chan struct{}, 1), frames: make(chan json.RawMessage), abandon: make(chan struct{}),
		stdoutDone: make(chan struct{}), stderrDone: make(chan struct{}), done: make(chan struct{}),
	}

	trackedMu.Lock()
	tracked[p] = o.Owner
	trackedMu.Unlock()

	//nolint:contextcheck // the call is bounded by the process
	go p.readStdout(stdout)
	go p.readStderr(stderr)
	go p.pump()
	go p.wait()

	id := newRequestID()

	ch, err := p.register(id)
	if err == nil {
		err = p.write(BuildInitialize(o, id))
	}

	if err != nil {
		return nil, p.failStart(err)
	}

	select {
	case r := <-ch:
		if r.err != nil {
			return nil, p.failStart(r.err)
		}

		return p, nil
	case <-ctx.Done():
		return nil, p.failStart(ctx.Err())
	}
}
