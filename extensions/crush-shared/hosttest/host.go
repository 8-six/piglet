// Package hosttest is an in-memory PiG host the crush packages' tests run an extension against.
package hosttest

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"maps"
	"net"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// Registration is what an extension announces to the host when it connects.
type Registration struct {
	Name      string     `json:"name"`
	Tools     []Tool     `json:"tools"`
	Commands  []Command  `json:"commands"`
	Shortcuts []Shortcut `json:"shortcuts"`
	Handlers  []Handler  `json:"handlers"`
	Flags     []Flag     `json:"flags"`
}

// Tool is a tool the extension declares.
type Tool struct {
	Name       string         `json:"name"`
	Parameters map[string]any `json:"parameters"`
}

// Command is a slash command the extension declares.
type Command struct {
	Name string `json:"name"`
}

// Shortcut is a key the extension binds.
type Shortcut struct {
	Key string `json:"key"`
}

// Handler is an event handler the extension registers.
type Handler struct {
	Event     string `json:"event"`
	HandlerID int    `json:"handler_id"` //nolint:tagliatelle // the host's wire name
}

// Flag is a command-line flag the extension declares.
type Flag struct {
	Name string `json:"name"`
}

// HandlerIDs are the IDs the extension gave its handlers of event, in the order it registered them.
func (r Registration) HandlerIDs(event string) []int {
	var ids []int

	for _, h := range r.Handlers {
		if h.Event == event {
			ids = append(ids, h.HandlerID)
		}
	}

	return ids
}

// Frame is one message of the host protocol.
type Frame struct {
	Type       string          `json:"type"`
	ID         string          `json:"id,omitempty"`
	Register   *Registration   `json:"register,omitempty"`
	Request    map[string]any  `json:"request,omitempty"`
	Response   *Response       `json:"response,omitempty"`
	CallResult json.RawMessage `json:"call_result,omitempty"` //nolint:tagliatelle // the host's wire name
	Ready      map[string]any  `json:"ready,omitempty"`
	Notify     map[string]any  `json:"notify,omitempty"`
	Call       *Call           `json:"call,omitempty"`
}

// Response is the extension's answer to a request.
type Response struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

// Error is a failed request's message.
type Error struct {
	Message string `json:"message"`
}

// Host is the host side of an in-memory connection to a running extension.
type Host struct {
	t    *testing.T
	conn net.Conn
	Reg  Registration
	next int
	Cwd  string

	Calls []Call // every call the extension made, in order
	// answers are a call's JSON reply by method, or "sessionRead:<method>"; the default is a bare session ID.
	Answers map[string]string
	Queued  map[string][]string // replies a method gives once each, in order, before its answer
}

// Call is one call the extension made to the host.
type Call struct {
	Method string          `json:"method"`
	Args   json.RawMessage `json:"args,omitempty"`
}

// Options are how the fake host presents itself in its ready message.
type Options struct {
	Cwd   string
	Mode  string
	NoUI  bool
	Width int

	State map[string]any // what the host's first state update says besides the UI: model, session, ...
}

// Serve runs ext against a fake host whose working directory is a new empty one and that has a UI.
func Serve(t *testing.T, ext *sdk.Extension) *Host {
	t.Helper()

	return ServeWith(t, ext, Options{})
}

// ServeWith runs ext against a fake host set up by opts that has sent its ready message.
func ServeWith(t *testing.T, ext *sdk.Extension, opts Options) *Host {
	t.Helper()

	if opts.Cwd == "" {
		opts.Cwd = t.TempDir()
	}

	if opts.Mode == "" {
		opts.Mode = "tui"
	}

	if opts.Width == 0 {
		opts.Width = 100
	}

	host, client := net.Pipe()

	t.Cleanup(func() { _ = host.Close() })

	go func() { _ = ext.RunWithConn(client) }()

	h := &Host{t: t, conn: host, Cwd: opts.Cwd, Answers: map[string]string{}, Queued: map[string][]string{}}

	first := h.Read()
	if first.Type != "register" || first.Register == nil {
		t.Fatalf("first Frame = %+v, want register", first)
	}

	h.Reg = *first.Register
	h.write(Frame{Type: "ready", Ready: map[string]any{"cwd": h.Cwd, "mode": opts.Mode, "width": opts.Width}})

	state := map[string]any{"hasUI": !opts.NoUI}
	maps.Copy(state, opts.State)
	h.Push(state)

	return h
}

// Request sends one request and answers the extension's host calls until its response arrives. Every call is answered
// with a session ID and no other data.
func (h *Host) Request(request map[string]any) *Response {
	h.t.Helper()

	h.next++
	id := "req-" + strconv.Itoa(h.next)
	h.write(Frame{Type: "request", ID: id, Request: request})

	for {
		in := h.Read()

		switch in.Type {
		case "call":
			h.write(Frame{Type: "call_result", ID: in.ID, CallResult: json.RawMessage(h.answer(in))})
		case "response":
			if in.ID == id {
				return in.Response
			}
		default:
		}
	}
}

// Event dispatches an event to every handler the extension registered for it, as PiG does, and returns the first
// handler's response.
func (h *Host) Event(name string, data map[string]any) *Response {
	h.t.Helper()

	ids := h.Reg.HandlerIDs(name)
	if len(ids) == 0 {
		h.t.Fatalf("no handler registered for %s", name)
	}

	args, err := json.Marshal(data)
	if err != nil {
		h.t.Fatal(err)
	}

	var first *Response

	for _, id := range ids {
		resp := h.Request(map[string]any{keyMethod: "event", "event": name, "handler_id": id, keyArgs: json.RawMessage(args)})
		if first == nil {
			first = resp
		}
	}

	return first
}

// Command runs the extension's slash command name with args.
func (h *Host) Command(name, args string) *Response {
	h.t.Helper()

	raw, err := json.Marshal(args)
	if err != nil {
		h.t.Fatal(err)
	}

	return h.Request(map[string]any{keyMethod: "command", keyTool: name, keyArgs: json.RawMessage(raw)})
}

// Tool calls the extension's tool name with params.
func (h *Host) Tool(name string, params map[string]any) *Response {
	h.t.Helper()

	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}

	return h.Request(map[string]any{
		keyMethod: "tool_call", keyTool: name, keyArgs: json.RawMessage(raw), "toolCallId": "call-1",
	})
}

// Properties are the parameters a tool declares, by name.
func (d Tool) Properties(t *testing.T) map[string]any {
	t.Helper()

	properties, ok := d.Parameters["properties"].(map[string]any)
	if !ok {
		t.Fatalf("tool %s has no properties: %v", d.Name, d.Parameters)
	}

	return properties
}

// Shortcut presses the extension's shortcut key.
func (h *Host) Shortcut(key string) *Response {
	h.t.Helper()

	return h.Request(map[string]any{keyMethod: "shortcut", keyTool: key})
}

// Push sends the extension a state update, as the host does when its session, model or UI change.
func (h *Host) Push(state map[string]any) {
	h.t.Helper()

	args := map[string]any{"state": state}
	h.write(Frame{Type: "notify", Notify: map[string]any{keyMethod: "state_update", keyArgs: args}})
}

// Publish delivers data on an event bus channel to the listener the extension registered for it.
func (h *Host) Publish(channel string, data any) {
	h.t.Helper()

	for _, call := range slices.Backward(h.Called("events.on")) {
		var args struct {
			Channel   string `json:"channel"`
			HandlerID string `json:"handlerId"`
		}

		err := json.Unmarshal(call.Args, &args)
		if err != nil {
			h.t.Fatal(err)
		}

		if args.Channel != channel {
			continue
		}

		raw, err := json.Marshal(data)
		if err != nil {
			h.t.Fatal(err)
		}

		h.Request(map[string]any{
			keyMethod: "events.dispatch",
			keyArgs:   map[string]any{"handlerId": args.HandlerID, "channel": channel, "json": json.RawMessage(raw)},
		})

		return
	}

	h.t.Fatalf("the extension listens on no %s channel", channel)
}

// Called is the calls the extension made to method, in order.
func (h *Host) Called(method string) []Call {
	var out []Call

	for _, c := range h.Calls {
		if c.Method == method {
			out = append(out, c)
		}
	}

	return out
}

// Await reads what the extension sends, answering its calls, until it has made a call to method, and returns that call.
func (h *Host) Await(method string) Call {
	h.t.Helper()

	if calls := h.Called(method); len(calls) > 0 {
		return calls[len(calls)-1]
	}

	for {
		in := h.Read()
		if in.Type != "call" {
			continue
		}

		h.write(Frame{Type: "call_result", ID: in.ID, CallResult: json.RawMessage(h.answer(in))})

		if in.Call.Method == method {
			return *in.Call
		}
	}
}

// Read takes the next frame the extension sent.
func (h *Host) Read() Frame {
	h.t.Helper()

	_ = h.conn.SetReadDeadline(time.Now().Add(ioTimeout))

	var size [4]byte

	_, err := io.ReadFull(h.conn, size[:])
	if err != nil {
		h.t.Fatalf("read Frame header: %v", err)
	}

	body := make([]byte, binary.BigEndian.Uint32(size[:]))

	_, err = io.ReadFull(h.conn, body)
	if err != nil {
		h.t.Fatalf("read Frame: %v", err)
	}

	var f Frame

	err = json.Unmarshal(body, &f)
	if err != nil {
		h.t.Fatalf("decode Frame %s: %v", body, err)
	}

	return f
}

// answer is the JSON reply to a call, and records the call.
func (h *Host) answer(in Frame) string {
	h.Calls = append(h.Calls, *in.Call)

	if queue := h.Queued[in.Call.Method]; len(queue) > 0 {
		h.Queued[in.Call.Method] = queue[1:]

		return queue[0]
	}

	if in.Call.Method == "sessionRead" {
		var args struct {
			Method string `json:"method"`
		}

		_ = json.Unmarshal(in.Call.Args, &args)

		if reply, ok := h.Answers["sessionRead:"+args.Method]; ok {
			return reply
		}
	}

	if reply, ok := h.Answers[in.Call.Method]; ok {
		return reply
	}

	return `{"result":{"sessionId":"main"}}`
}

func (h *Host) write(f Frame) {
	h.t.Helper()

	body, err := json.Marshal(f)
	if err != nil {
		h.t.Fatal(err)
	}

	out := make([]byte, frameHeader, frameHeader+len(body))
	binary.BigEndian.PutUint32(out, uint32(len(body))) //nolint:gosec // a test Frame is far below 4 GiB

	_ = h.conn.SetWriteDeadline(time.Now().Add(ioTimeout))

	_, err = h.conn.Write(append(out, body...))
	if err != nil {
		h.t.Fatalf("write Frame: %v", err)
	}
}

// frameHeader is the length prefix of a frame, in bytes; ioTimeout bounds each read and write.
const (
	frameHeader = 4
	ioTimeout   = 5 * time.Second
)

// The request keys that carry a call's arguments and its tool, command or shortcut name.
const (
	keyArgs   = "args"
	keyMethod = "method"
	keyTool   = "tool"
)
