package crushcacheawareprune

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// registration is what an extension announces to the host when it connects.
type registration struct {
	Name     string        `json:"name"`
	Tools    []toolDecl    `json:"tools"`
	Commands []commandDecl `json:"commands"`
	Handlers []handlerDecl `json:"handlers"`
	Flags    []flagDecl    `json:"flags"`
}

type toolDecl struct {
	Name       string         `json:"name"`
	Parameters map[string]any `json:"parameters"`
}

type commandDecl struct {
	Name string `json:"name"`
}

type handlerDecl struct {
	Event     string `json:"event"`
	HandlerID int    `json:"handler_id"` //nolint:tagliatelle // the host's wire name
}

type flagDecl struct {
	Name string `json:"name"`
}

// handlerID is the ID the extension gave its handler of event, or -1 when it registered none.
func (r registration) handlerID(event string) int {
	for _, h := range r.Handlers {
		if h.Event == event {
			return h.HandlerID
		}
	}

	return -1
}

// frame is one message of the host protocol.
type frame struct {
	Type       string          `json:"type"`
	ID         string          `json:"id,omitempty"`
	Register   *registration   `json:"register,omitempty"`
	Request    map[string]any  `json:"request,omitempty"`
	Response   *frameResponse  `json:"response,omitempty"`
	CallResult json.RawMessage `json:"call_result,omitempty"` //nolint:tagliatelle // the host's wire name
	Ready      map[string]any  `json:"ready,omitempty"`
}

type frameResponse struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  *frameError     `json:"error,omitempty"`
}

type frameError struct {
	Message string `json:"message"`
}

// fakeHost is the host side of an in-memory connection to a running extension.
type fakeHost struct {
	t    *testing.T
	conn net.Conn
	reg  registration
	next int
	cwd  string
}

// serve runs ext against a fake host whose working directory is a new empty one.
func serve(t *testing.T, ext *sdk.Extension) *fakeHost {
	t.Helper()

	return serveIn(t, ext, t.TempDir())
}

// serveIn runs ext against a fake host in cwd that has sent its ready message.
func serveIn(t *testing.T, ext *sdk.Extension, cwd string) *fakeHost {
	t.Helper()

	host, client := net.Pipe()

	t.Cleanup(func() { _ = host.Close() })

	go func() { _ = ext.RunWithConn(client) }()

	h := &fakeHost{t: t, conn: host, cwd: cwd}

	first := h.read()
	if first.Type != "register" || first.Register == nil {
		t.Fatalf("first frame = %+v, want register", first)
	}

	h.reg = *first.Register
	h.write(frame{Type: "ready", Ready: map[string]any{"cwd": h.cwd, "width": 80}})

	return h
}

// request sends one request and answers the extension's host calls until its response arrives. Every call is answered
// with a session ID and no other data.
func (h *fakeHost) request(request map[string]any) *frameResponse {
	h.t.Helper()

	h.next++
	id := "req-" + strconv.Itoa(h.next)
	h.write(frame{Type: "request", ID: id, Request: request})

	for {
		in := h.read()

		switch in.Type {
		case "call":
			h.write(frame{Type: "call_result", ID: in.ID, CallResult: json.RawMessage(`{"result":{"sessionId":"main"}}`)})
		case "response":
			if in.ID == id {
				return in.Response
			}
		default:
		}
	}
}

// event dispatches an event to the handler the extension registered for it.
func (h *fakeHost) event(name string, data map[string]any) *frameResponse {
	h.t.Helper()

	id := h.reg.handlerID(name)
	if id < 0 {
		h.t.Fatalf("no handler registered for %s", name)
	}

	args, err := json.Marshal(data)
	if err != nil {
		h.t.Fatal(err)
	}

	return h.request(map[string]any{"method": "event", "event": name, "handler_id": id, "args": json.RawMessage(args)})
}

// command runs the extension's slash command name with args.
func (h *fakeHost) command(name, args string) *frameResponse {
	h.t.Helper()

	raw, err := json.Marshal(args)
	if err != nil {
		h.t.Fatal(err)
	}

	return h.request(map[string]any{"method": "command", "tool": name, "args": json.RawMessage(raw)})
}

// tool calls the extension's tool name with params, as the host does when the model uses it.
func (h *fakeHost) tool(name string, params map[string]any) *frameResponse {
	h.t.Helper()

	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}

	return h.request(map[string]any{
		"method": "tool_call", "tool": name, "args": json.RawMessage(raw), "toolCallId": "call-1",
	})
}

func (h *fakeHost) write(f frame) {
	h.t.Helper()

	body, err := json.Marshal(f)
	if err != nil {
		h.t.Fatal(err)
	}

	out := make([]byte, 4, 4+len(body))
	binary.BigEndian.PutUint32(out, uint32(len(body))) //nolint:gosec // a test frame is far below 4 GiB

	_ = h.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))

	_, err = h.conn.Write(append(out, body...))
	if err != nil {
		h.t.Fatalf("write frame: %v", err)
	}
}

func (h *fakeHost) read() frame {
	h.t.Helper()

	_ = h.conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	var size [4]byte

	_, err := io.ReadFull(h.conn, size[:])
	if err != nil {
		h.t.Fatalf("read frame header: %v", err)
	}

	body := make([]byte, binary.BigEndian.Uint32(size[:]))

	_, err = io.ReadFull(h.conn, body)
	if err != nil {
		h.t.Fatalf("read frame: %v", err)
	}

	var f frame

	err = json.Unmarshal(body, &f)
	if err != nil {
		h.t.Fatalf("decode frame %s: %v", body, err)
	}

	return f
}
