package crushproviderclaude

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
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
	HandlerID int    `json:"handler_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
}

type flagDecl struct {
	Name string `json:"name"`
}

// frame is one message of the host protocol.
type frame struct {
	Type       string          `json:"type"`
	ID         string          `json:"id,omitempty"`
	Register   *registration   `json:"register,omitempty"`
	Request    map[string]any  `json:"request,omitempty"`
	Response   *frameResponse  `json:"response,omitempty"`
	CallResult json.RawMessage `json:"call_result,omitempty"` //nolint:tagliatelle // wire format of the Claude Code CLI
	Call       *callFrame      `json:"call,omitempty"`
	Ready      map[string]any  `json:"ready,omitempty"`
}

// callFrame is a call the extension makes to the host.
type callFrame struct {
	Method string          `json:"method"`
	Args   json.RawMessage `json:"args,omitempty"`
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

	calls   []callFrame       // the host calls the extension made, in order
	answers map[string]string // the JSON result per host call method; any other call gets a session ID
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
			h.calls = append(h.calls, *in.Call)

			result := `{"sessionId":"main"}`
			if answer, ok := h.answers[in.Call.Method]; ok {
				result = answer
			}

			h.write(frame{Type: "call_result", ID: in.ID, CallResult: json.RawMessage(`{"result":` + result + `}`)})
		case "response":
			if in.ID == id {
				return in.Response
			}
		default:
		}
	}
}

// eventAll dispatches an event to every handler the extension registered for it, in registration order.
func (h *fakeHost) eventAll(name string, data map[string]any) []*frameResponse {
	h.t.Helper()

	args, err := json.Marshal(data)
	if err != nil {
		h.t.Fatal(err)
	}

	var out []*frameResponse

	for _, handler := range h.reg.Handlers {
		if handler.Event != name {
			continue
		}

		out = append(out, h.request(map[string]any{
			"method": "event", "event": name, "handler_id": handler.HandlerID, "args": json.RawMessage(args),
		}))
	}

	return out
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

func (h *fakeHost) write(f frame) {
	h.t.Helper()

	body, err := json.Marshal(f)
	if err != nil {
		h.t.Fatal(err)
	}

	out := make([]byte, 4, 4+len(body))
	//nolint:gosec // G115: the value is a small count
	binary.BigEndian.PutUint32(out, uint32(len(body)))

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

// notices are the messages of the ui.notify calls the extension made so far.
func (h *fakeHost) notices() []string {
	var out []string

	for _, c := range h.calls {
		if c.Method != "ui.notify" {
			continue
		}

		var args struct {
			Message string `json:"message"`
		}

		if json.Unmarshal(c.Args, &args) == nil {
			out = append(out, args.Message)
		}
	}

	return out
}

// serveApp runs a new extension that is registered on a, which may name an agent directory.
func serveApp(t *testing.T, a *app) *fakeHost {
	t.Helper()

	e := sdk.New(Name)
	register(e, a)

	return serve(t, e)
}

// appIn is an app as if the host had named agentDir as the agent directory.
func appIn(t *testing.T, agentDir string) *app {
	t.Helper()

	a := newApp()
	a.agentDir = agentDir
	a.plans = nil // a configured plan, so no test runs `claude auth status`

	return a
}
