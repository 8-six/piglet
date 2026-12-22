package ccproto

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"syscall"
	"time"
	"unicode/utf8"
)

// failStart tears the child down and, when it exited on its own, appends its exit text (with the stderr tail).
func (p *Process) failStart(err error) error {
	err = fmt.Errorf("initialize: %w", err)
	if p.abort() {
		return err
	}

	werr := p.Wait()
	if werr != nil {
		return fmt.Errorf("%w: %w", err, werr)
	}

	return err
}

// abort gives the child DrainGrace to exit by itself, then kills it and waits for it to be reaped.
func (p *Process) abort() (killed bool) {
	select {
	case <-p.done:
	case <-time.After(DrainGrace):
		_ = p.cmd.Process.Kill() // the process may have exited already
		killed = true

		<-p.done
	}

	p.abandonFrames()

	return killed
}

func (p *Process) abandonFrames() { p.abandonMu.Do(func() { close(p.abandon) }) }

func (p *Process) write(line []byte) error {
	p.wmu.Lock()
	defer p.wmu.Unlock()

	p.fmu.Lock()
	closed, ended := p.closed, p.stdinEnded
	p.fmu.Unlock()

	if closed {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return errors.New("claude process is closed")
	}

	if ended {
		return nil // writes to ended stdin are dropped (reference 1.4)
	}

	_, err := p.stdin.Write(append(slices.Clip(line), '\n'))
	if err != nil {
		return fmt.Errorf("write to claude: %w", err)
	}

	return nil
}

func (p *Process) readStdout(r io.Reader) {
	defer close(p.stdoutDone)

	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			p.dispatch(line)
		}

		if err != nil {
			break
		}
	}

	p.cancelAll()
	p.failPending()
	p.qmu.Lock()
	p.eof = true
	p.qmu.Unlock()
	p.notify()
}

func (p *Process) dispatch(line []byte) {
	var frame struct {
		Type json.RawMessage `json:"type"`
	}
	if json.Unmarshal(line, &frame) != nil {
		return // non-JSON stdout is ignored (reference 1.4)
	}
	// Only the type is read up front, as the SDK switches on it: a frame whose other fields have unexpected types still
	// reaches Frames. A non-string type is no control frame.
	var typ string

	_ = json.Unmarshal(frame.Type, &typ) // malformed input keeps the zero value
	switch typ {
	case typeControlRequest, typeControlResponse, "control_cancel_request":
		var h frameHead
		if json.Unmarshal(line, &h) != nil {
			return // a control frame whose ids are not strings cannot be paired or answered
		}

		switch typ {
		case typeControlRequest:
			p.serveRequest(h)
		case typeControlResponse:
			p.deliver(h)
		default:
			p.cancelInflight(h.RequestID)
		}
	case "keep_alive", "transcript_mirror":
	default:
		p.qmu.Lock()
		p.queue = append(p.queue, json.RawMessage(line))
		p.qmu.Unlock()
		p.notify()
	}
}

func (p *Process) notify() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *Process) pump() {
	defer close(p.frames)

	for {
		p.qmu.Lock()
		if len(p.queue) > 0 {
			f := p.queue[0]
			p.queue = p.queue[1:]
			p.qmu.Unlock()

			select {
			case p.frames <- f:
			case <-p.abandon:
				return
			}

			continue
		}

		eof := p.eof
		p.qmu.Unlock()

		if eof {
			return
		}

		select {
		case <-p.wake:
		case <-p.abandon:
			return
		}
	}
}

func (p *Process) readStderr(r io.Reader) {
	defer close(p.stderrDone)

	buf := make([]byte, readChunk)

	var carry []byte

	for {
		n, err := r.Read(buf)
		//nolint:gocritic // carry is a fresh copy each round, so data may take its array
		data := append(carry, buf[:n]...)
		cut := completeRunes(data)
		chunk := string(data[:cut])
		carry = append([]byte(nil), data[cut:]...)

		if chunk != "" {
			p.mu.Lock()

			p.tail = append(p.tail, []rune(chunk)...)
			if len(p.tail) > stderrTailChars {
				p.tail = append([]rune(nil), p.tail[len(p.tail)-stderrTailChars:]...)
			}
			p.mu.Unlock()
			p.forwardStderr(chunk)
		}

		if err != nil {
			return
		}
	}
}

// forwardStderr hands chunk to the consumer; a panic there is dropped so the reader keeps draining stderr.
func (p *Process) forwardStderr(chunk string) {
	if p.handlers.OnStderr == nil {
		return
	}

	defer func() { _ = recover() }()

	p.handlers.OnStderr(chunk)
}

// Wait blocks until exit and returns the SDK's exit error texts (nil for exit 0).
func (p *Process) Wait() error {
	<-p.done
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.waitErr
}

// wait reaps the child, gives the pipes DrainGrace to reach EOF (a grandchild may hold them open), then publishes the
// exit error and closes done.
func (p *Process) wait() { //nolint:revive // reference shape
	state, err := p.cmd.Process.Wait()
	timer := time.AfterFunc(DrainGrace, p.closeReaders)
	<-p.stdoutDone
	<-p.stderrDone
	timer.Stop()
	p.closeReaders()
	_ = p.stdin.Close() // nothing to do if close fails during teardown
	p.cancelAll()
	trackedMu.Lock()
	delete(tracked, p)
	trackedMu.Unlock()
	p.mu.Lock()
	p.waitErr = p.exitError(state, err)
	p.mu.Unlock()
	close(p.done)
}

// closeReaders closes the pipe read ends exactly once (cmd.Wait is not used, so nothing else does).
func (p *Process) closeReaders() {
	p.closeOnce.Do(func() { _ = p.stdout.Close(); _ = p.stderr.Close() })
}

// exitError renders the SDK's texts; the caller holds p.mu.
func (p *Process) exitError(state *os.ProcessState, err error) error {
	if err != nil {
		return fmt.Errorf("wait for claude: %w", err)
	}

	if state.Success() {
		return nil
	}

	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		//nolint:err113,staticcheck // the user sees this text as the reference words it, so it stays unwrapped
		return fmt.Errorf("Claude Code process terminated by signal %s", signalName(ws.Signal()))
	}

	//nolint:err113,staticcheck // the user sees this text as the reference words it, so it stays unwrapped
	return fmt.Errorf("Claude Code process exited with code %d. stderr: %s", state.ExitCode(), string(p.tail))
}

// signalName is the name Node reports for s, or its number for a signal not listed here.
func signalName(s syscall.Signal) string {
	//nolint:exhaustive // every other signal is reported by its number
	switch s {
	case syscall.SIGTERM:
		return "SIGTERM"
	case syscall.SIGKILL:
		return "SIGKILL"
	case syscall.SIGINT:
		return "SIGINT"
	case syscall.SIGHUP:
		return "SIGHUP"
	case syscall.SIGPIPE:
		return "SIGPIPE"
	case syscall.SIGQUIT:
		return "SIGQUIT"
	case syscall.SIGABRT:
		return "SIGABRT"
	case syscall.SIGSEGV:
		return "SIGSEGV"
	case syscall.SIGBUS:
		return "SIGBUS"
	}

	return strconv.Itoa(int(s))
}

// completeRunes returns the length of the prefix of b that does not end inside a multi-byte rune.
func completeRunes(b []byte) int {
	for i := 1; i < utf8.UTFMax && i <= len(b); i++ {
		if utf8.RuneStart(b[len(b)-i]) {
			if !utf8.FullRune(b[len(b)-i:]) {
				return len(b) - i
			}

			break
		}
	}

	return len(b)
}

// readChunk is the size of one read from the child process.
const readChunk = 4096
