package ccproto

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"strconv"
	"syscall"
	"time"
)

// frameHead is the part of a stdout frame the transport inspects.
type frameHead struct {
	Type      string          `json:"type"`
	RequestID string          `json:"request_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
	Request   json.RawMessage `json:"request"`
	//nolint:revive // the shape follows the reference
	Response *struct {
		Subtype   string          `json:"subtype"`
		RequestID string          `json:"request_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
		Response  json.RawMessage `json:"response"`
		Error     string          `json:"error"`
	} `json:"response"`
}

type controlResult struct {
	payload json.RawMessage
	err     error
}

// newRequestID mirrors Math.random().toString(36).slice(2, 15): up to 13 base36 characters.
func newRequestID() string { return strconv.FormatUint(rand.Uint64(), 36) } //nolint:gosec

func marshalFrame(v any) ([]byte, error) {
	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)

	err := enc.Encode(v)
	if err != nil {
		return nil, err
	}

	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// Interrupt sends the interrupt control request and returns the raw response payload.
func (p *Process) Interrupt(ctx context.Context) (json.RawMessage, error) {
	return p.request(ctx, map[string]any{fieldSubtype: "interrupt", "cancel_queued": true})
}

// Usage sends get_usage and returns the raw /usage payload: the plan's labelled limit rows, among others.
func (p *Process) Usage(ctx context.Context) (json.RawMessage, error) {
	return p.request(ctx, map[string]any{fieldSubtype: "get_usage", "skip_behaviors": true})
}

// WriteUser sends one user turn.
func (p *Process) WriteUser(msg UserMessage) error { return p.writeJSON(msg) }

// EndInput closes stdin; later writes are dropped.
func (p *Process) EndInput() error {
	p.fmu.Lock()
	ended := p.stdinEnded
	p.stdinEnded = true
	p.fmu.Unlock()

	if ended {
		return nil
	}

	return p.stdin.Close()
}

// Frames delivers every non-control stdout frame in order and closes on stdout EOF.
func (p *Process) Frames() <-chan json.RawMessage { return p.frames }

// Done is closed once the child has exited.
func (p *Process) Done() <-chan struct{} { return p.done }

// StderrTail returns the last 2048 characters of stderr.
func (p *Process) StderrTail() string {
	p.mu.Lock()
	defer p.mu.Unlock()

	return string(p.tail)
}

// Close ends stdin, then escalates to SIGTERM after CloseGrace and SIGKILL after a further KillGrace.
func (p *Process) Close(ctx context.Context) error {
	p.fmu.Lock()
	p.closed = true
	ended := p.stdinEnded
	p.stdinEnded = true
	p.fmu.Unlock()

	if !ended {
		_ = p.stdin.Close() // outside the lock: closing the pipe also unblocks a pending write
	}

	defer p.abandonFrames()

	for _, step := range []struct {
		wait time.Duration
		sig  syscall.Signal
	}{{CloseGrace, syscall.SIGTERM}, {KillGrace, syscall.SIGKILL}} {
		timer := time.NewTimer(step.wait)
		select {
		case <-p.done:
			timer.Stop()

			return nil
		case <-ctx.Done():
			timer.Stop()
			// Nothing escalates once Close returns, so a caller that stops waiting must not leave the child running.
			_ = p.cmd.Process.Kill()

			return ctx.Err()
		case <-timer.C:
			_ = p.cmd.Process.Signal(step.sig) // the process may have exited already
		}
	}

	select {
	case <-p.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *Process) writeJSON(v any) error {
	line, err := marshalFrame(v)
	if err != nil {
		return err
	}

	return p.write(line)
}

// register reserves a response slot for an outbound request id.
func (p *Process) register(id string) (chan controlResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.stdoutClosed {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return nil, errors.New("claude process closed")
	}

	ch := make(chan controlResult, 1)
	p.pending[id] = ch

	return ch, nil
}

func (p *Process) unregister(id string) {
	p.mu.Lock()
	delete(p.pending, id)
	p.mu.Unlock()
}

// request sends a control request and waits for its response; on ctx cancellation it sends control_cancel_request.
func (p *Process) request(ctx context.Context, request any) (json.RawMessage, error) {
	id := newRequestID()

	ch, err := p.register(id)
	if err != nil {
		return nil, err
	}

	err = p.writeJSON(map[string]any{fieldType: typeControlRequest, fieldRequestID: id, "request": request})
	if err != nil {
		p.unregister(id)

		return nil, err
	}

	select {
	case r := <-ch:
		return r.payload, r.err
	case <-ctx.Done():
		p.unregister(id)
		// The process may have exited; its exit is reported by the reader.
		_ = p.writeJSON(map[string]any{fieldType: "control_cancel_request", fieldRequestID: id})

		return nil, ctx.Err()
	}
}

// deliver hands a control_response to its waiter; responses with ids that are not ours (CLI echoes) are dropped.
func (p *Process) deliver(h frameHead) {
	if h.Response == nil {
		return
	}

	p.mu.Lock()
	ch, ok := p.pending[h.Response.RequestID]
	delete(p.pending, h.Response.RequestID)
	p.mu.Unlock()

	if !ok {
		return
	}

	if h.Response.Subtype == fieldError {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		ch <- controlResult{err: errors.New(h.Response.Error)}

		return
	}

	ch <- controlResult{payload: h.Response.Response}
}

// failPending rejects every outstanding request once stdout is gone.
func (p *Process) failPending() {
	p.mu.Lock()
	pending := p.pending
	p.pending = map[string]chan controlResult{}
	p.stdoutClosed = true
	p.mu.Unlock()

	for _, ch := range pending {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		ch <- controlResult{err: errors.New("claude process closed before responding")}
	}
}
