package pigclaudeagent

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

type frame map[string]any

// mockPiG plays the host side of the extension protocol, so commands and events run with a real [sdk.Context].
type mockPiG struct {
	t        *testing.T
	nc       net.Conn
	incoming chan frame
	register frame

	mu      sync.Mutex
	results map[string]any // the result of each host call, by method
	calls   []frame
	next    int
}

// startPiG serves the extension that build registers, in a working directory of cwd.
func startPiG(t *testing.T, cwd string, build func(e *sdk.Extension)) *mockPiG {
	t.Helper()

	e := sdk.New(Name)
	build(e)

	ours, theirs := net.Pipe()
	served := make(chan error, 1)

	go func() { served <- e.RunWithConn(theirs) }()

	p := &mockPiG{t: t, nc: ours, incoming: make(chan frame, 64), results: map[string]any{}}

	go p.read()

	t.Cleanup(func() {
		_ = ours.Close()

		err := <-served
		t.Logf("the extension stopped: %v", err)
	})

	p.register = p.receive()
	p.write(frame{"type": "ready", "ready": frame{"cwd": cwd, "mode": "tui", "width": 80}})

	return p
}

func (p *mockPiG) read() {
	defer close(p.incoming)

	for {
		var header [4]byte

		_, err := io.ReadFull(p.nc, header[:])
		if err != nil {
			return
		}

		data := make([]byte, binary.BigEndian.Uint32(header[:]))

		_, err = io.ReadFull(p.nc, data)
		if err != nil {
			return
		}

		var f frame

		err = json.Unmarshal(data, &f)
		if err != nil {
			return
		}

		p.incoming <- f
	}
}

func (p *mockPiG) receive() frame {
	p.t.Helper()

	select {
	case f, open := <-p.incoming:
		if !open {
			p.t.Fatal("the extension closed the connection")
		}

		return f
	case <-time.After(10 * time.Second):
		p.t.Fatal("no frame from the extension")

		return nil
	}
}

func (p *mockPiG) write(f frame) {
	p.t.Helper()

	data, err := json.Marshal(f)
	if err != nil {
		p.t.Fatal(err)
	}

	//nolint:gosec // a test frame is far below 4 GiB
	header := binary.BigEndian.AppendUint32(nil, uint32(len(data)))

	_, err = p.nc.Write(append(header, data...))
	if err != nil {
		p.t.Fatal(err)
	}
}

// request sends one request and answers the calls it makes until the response arrives.
func (p *mockPiG) request(request frame) frame {
	p.t.Helper()
	p.next++

	id := "r" + strconv.Itoa(p.next)
	p.write(frame{"type": "request", "id": id, "request": request})

	for {
		f := p.receive()

		switch f["type"] {
		case "call":
			p.answer(f)
		case "response":
			if f["id"] == id {
				response, _ := f["response"].(map[string]any)

				return response
			}
		default:
		}
	}
}

func (p *mockPiG) answer(f frame) {
	p.t.Helper()

	call, _ := f["call"].(map[string]any)
	method, _ := call["method"].(string)

	p.mu.Lock()
	p.calls = append(p.calls, frame(call))
	result := p.results[method]
	p.mu.Unlock()

	p.write(frame{"type": "call_result", "id": f["id"], "call_result": frame{"result": result}})
}

// command runs /claude with args and returns the error it reported, empty when it succeeded.
func (p *mockPiG) command(args string) string {
	p.t.Helper()

	response := p.request(frame{"method": "command", "tool": ClaudeCommand, "args": args})
	failure, _ := response["error"].(map[string]any)
	message, _ := failure["message"].(string)

	return message
}

// emit runs every handler registered for event.
func (p *mockPiG) emit(event string, data frame) {
	p.t.Helper()

	register, _ := p.register["register"].(map[string]any)
	handlers, _ := register["handlers"].([]any)

	for _, raw := range handlers {
		h, _ := raw.(map[string]any)
		if h["event"] == event {
			p.request(frame{"method": "event", "event": event, "handler_id": h["handler_id"], "args": data})
		}
	}
}

// called returns the arguments of every call to method.
func (p *mockPiG) called(method string) []map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()

	var out []map[string]any

	for _, call := range p.calls {
		if call["method"] == method {
			args, _ := call["args"].(map[string]any)
			out = append(out, args)
		}
	}

	return out
}

// lastNotice is the message of the latest notification.
func (p *mockPiG) lastNotice() string {
	all := p.called("ui.notify")
	if len(all) == 0 {
		return ""
	}

	message, _ := all[len(all)-1]["message"].(string)

	return message
}

func TestHost_RecoversWithoutAContext(t *testing.T) {
	h := host{}
	h.Notify("x", "info")
	h.SetStatus("k", "v")
	h.ClearStatus("k")

	if h.Mode() != "" {
		t.Error("a zero context has a mode")
	}
}
