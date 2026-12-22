// Package pigmock plays PiG's side of the extension protocol, so tests run commands, events and tools with a real
// [sdk.Context].
package pigmock

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

const (
	keyType   = "type"
	keyArgs   = "args"
	keyMethod = "method"

	width = 80 // the terminal reported to the extension

	frameBuffer = 64
	frameWait   = 10 * time.Second
)

// Frame is one protocol message, or a member of one.
type Frame map[string]any

// Host is a connected fake PiG.
//
// It answers every host call with the value set by [Host.Answer], and with null for a method it was not told about.
type Host struct {
	t        testing.TB
	nc       net.Conn
	incoming chan Frame
	register Frame

	mu      sync.Mutex
	answers map[string]any
	calls   []Frame
	next    int
}

// Start serves the extension that build registers, in a session whose working directory is cwd and which has a UI.
//
// The connection closes when the test ends.
func Start(tb testing.TB, cwd string, build func(e *sdk.Extension)) *Host {
	tb.Helper()

	e := sdk.New("pigmock")
	build(e)

	ours, theirs := net.Pipe()
	served := make(chan error, 1)

	go func() { served <- e.RunWithConn(theirs) }()

	h := &Host{t: tb, nc: ours, incoming: make(chan Frame, frameBuffer), answers: map[string]any{}}

	go h.read()

	tb.Cleanup(func() {
		_ = ours.Close() // the test is over
		err := <-served
		tb.Logf("the extension stopped: %v", err)
	})

	h.register = h.receive()
	ready := Frame{"cwd": cwd, "mode": "tui", "width": width, "state": Frame{"hasUI": true}}
	h.write(Frame{keyType: "ready", "ready": ready})

	return h
}

// Answer sets the result of every later call to method.
func (h *Host) Answer(method string, result any) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.answers[method] = result
}

// Registered returns the field of every entry under key in the register message, such as the name of every tool.
func (h *Host) Registered(key, field string) []string {
	register, _ := h.register["register"].(map[string]any)
	list, _ := register[key].([]any)
	out := make([]string, 0, len(list))

	for _, raw := range list {
		item, _ := raw.(map[string]any)
		name, _ := item[field].(string)
		out = append(out, name)
	}

	return out
}

// Command runs the command name with args and returns the error it reported, empty when it succeeded.
func (h *Host) Command(name, args string) string {
	h.t.Helper()

	_, failure := h.request(Frame{keyMethod: "command", "tool": name, keyArgs: args})

	return failure
}

// Tool runs the tool name and returns its result, or the error it reported.
func (h *Host) Tool(name string, params map[string]any) (result any, failure string) {
	h.t.Helper()

	return h.request(Frame{keyMethod: "tool_call", "tool": name, "tool_call_id": "call", keyArgs: params})
}

// Emit runs every handler registered for event and returns the last result that is not nil, without the envelope the
// SDK puts around the result of a tool_call or before_agent_start handler.
func (h *Host) Emit(event string, data map[string]any) any {
	h.t.Helper()

	register, _ := h.register["register"].(map[string]any)
	handlers, _ := register["handlers"].([]any)

	var last any

	for _, raw := range handlers {
		handler, _ := raw.(map[string]any)
		if handler["event"] != event {
			continue
		}

		result, failure := h.request(Frame{
			keyMethod: "event", "event": event, "handler_id": handler["handler_id"], keyArgs: data,
		})
		if failure != "" {
			h.t.Errorf("%s: %s", event, failure)
		}

		if result = unwrap(result); result != nil {
			last = result
		}
	}

	return last
}

func unwrap(result any) any {
	m, _ := result.(map[string]any)

	for _, key := range []string{"_pigToolCallResult", "_pigPromptResult"} {
		if inner, wrapped := m[key]; wrapped {
			return inner
		}
	}

	return result
}

// Called returns the arguments of every call to method so far.
func (h *Host) Called(method string) []map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()

	var out []map[string]any

	for _, call := range h.calls {
		if call[keyMethod] == method {
			args, _ := call[keyArgs].(map[string]any)
			out = append(out, args)
		}
	}

	return out
}

// Methods returns the method of every call so far, without repeats.
func (h *Host) Methods() []string {
	h.mu.Lock()
	defer h.mu.Unlock()

	var out []string

	for _, call := range h.calls {
		method, _ := call[keyMethod].(string)
		if !slices.Contains(out, method) {
			out = append(out, method)
		}
	}

	return out
}

// Notice is the message of the latest notification, empty when there is none.
func (h *Host) Notice() string {
	all := h.Called("ui.notify")
	if len(all) == 0 {
		return ""
	}

	message, _ := all[len(all)-1]["message"].(string)

	return message
}

// request sends one request and answers the calls it makes until the response arrives.
func (h *Host) request(request Frame) (result any, failure string) {
	h.t.Helper()
	h.next++

	id := "r" + strconv.Itoa(h.next)
	h.write(Frame{keyType: "request", "id": id, "request": request})

	for {
		f := h.receive()

		switch f[keyType] {
		case "call":
			h.reply(f)
		case "response":
			if f["id"] == id {
				response, _ := f["response"].(map[string]any)
				reported, _ := response["error"].(map[string]any)
				failure, _ = reported["message"].(string)

				return response["result"], failure
			}
		default:
		}
	}
}

func (h *Host) reply(f Frame) {
	h.t.Helper()

	call, _ := f["call"].(map[string]any)
	method, _ := call[keyMethod].(string)

	h.mu.Lock()
	h.calls = append(h.calls, call)
	result := h.answers[method]
	h.mu.Unlock()

	h.write(Frame{keyType: "call_result", "id": f["id"], "call_result": Frame{"result": result}})
}

func (h *Host) receive() Frame {
	h.t.Helper()

	select {
	case f, open := <-h.incoming:
		if !open {
			h.t.Fatal("the extension closed the connection")
		}

		return f
	case <-time.After(frameWait):
		h.t.Fatal("no frame from the extension")

		return nil
	}
}

func (h *Host) write(f Frame) {
	h.t.Helper()

	data, err := json.Marshal(f)
	if err != nil {
		h.t.Fatal(err)
	}

	//nolint:gosec // a test frame is far below 4 GiB
	header := binary.BigEndian.AppendUint32(nil, uint32(len(data)))

	_, err = h.nc.Write(append(header, data...))
	if err != nil {
		h.t.Fatal(err)
	}
}

// read forwards the extension's frames until the connection closes.
func (h *Host) read() {
	defer close(h.incoming)

	for {
		var header [4]byte

		_, err := io.ReadFull(h.nc, header[:])
		if err != nil {
			return
		}

		data := make([]byte, binary.BigEndian.Uint32(header[:]))

		_, err = io.ReadFull(h.nc, data)
		if err != nil {
			return
		}

		var f Frame

		err = json.Unmarshal(data, &f)
		if err != nil {
			return
		}

		h.incoming <- f
	}
}

// AgentDir points the SDK's host facts at a fresh agent directory, as PiG does in the environment it starts an
// extension with, and returns it.
func AgentDir(tb testing.TB) string {
	tb.Helper()

	dir := tb.TempDir()

	//nolint:errchkjson // plain strings, so encoding cannot fail
	info, _ := json.Marshal(Frame{"agentDir": dir, "configDirName": ".pi", "version": "0.9.5"})
	tb.Setenv("PIG_EXT_HOST_INFO", string(info))

	return dir
}
