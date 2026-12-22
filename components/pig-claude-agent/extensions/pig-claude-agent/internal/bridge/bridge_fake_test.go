package bridge

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccproto"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccsession"
)

type fakeHost struct {
	mu      sync.Mutex
	cwd     string
	id      string
	notices []string
}

func (h *fakeHost) Notify(message, _ string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.notices = append(h.notices, message)
}

func (h *fakeHost) SessionID() (string, error)    { return h.id, nil }
func (h *fakeHost) Cwd() string                   { return h.cwd }
func (h *fakeHost) AgentDir() string              { return "" }
func (h *fakeHost) ConfigDirName() string         { return ".pig" }
func (h *fakeHost) SystemPrompt() (string, error) { return "", nil }
func (h *fakeHost) Mode() string                  { return "print" }

// fakeClient stands in for one Claude Code process.
type fakeClient struct {
	opts     ccproto.Options
	handlers ccproto.Handlers

	frames  chan json.RawMessage
	written chan ccproto.UserMessage
	ended   chan struct{}
	done    chan struct{}

	endOnce, doneOnce sync.Once
}

func (c *fakeClient) Frames() <-chan json.RawMessage { return c.frames }

func (c *fakeClient) WriteUser(m ccproto.UserMessage) error {
	c.written <- m

	return nil
}

func (c *fakeClient) EndInput() error {
	c.endOnce.Do(func() { close(c.ended) })

	return nil
}

func (c *fakeClient) Interrupt(context.Context) (json.RawMessage, error) { return nil, nil }
func (c *fakeClient) Usage(context.Context) (json.RawMessage, error)     { return nil, nil }
func (c *fakeClient) Wait() error                                        { return nil }
func (c *fakeClient) StderrTail() string                                 { return "" }
func (c *fakeClient) Done() <-chan struct{}                              { return c.done }

func (c *fakeClient) Close(context.Context) error {
	c.doneOnce.Do(func() { close(c.done) })

	return nil
}

// send delivers frames to the bridge.
func (c *fakeClient) send(frames ...map[string]any) {
	for _, f := range frames {
		//nolint:errchkjson // plain values, so encoding cannot fail
		raw, _ := json.Marshal(f)
		select {
		case c.frames <- raw:
		case <-c.done:
			return
		}
	}
}

// exit ends the process: stdout closes and the child is reaped.
func (c *fakeClient) exit() {
	close(c.frames)
	c.doneOnce.Do(func() { close(c.done) })
}

type harness struct {
	t    *testing.T
	b    *Bridge
	host *fakeHost

	mu     sync.Mutex
	spawns []*fakeClient
	// script plays the process of the n-th spawn.
	script func(n int, c *fakeClient)
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CLAUDE_BRIDGE_DEBUG_PATH", "")

	h := &harness{t: t, host: &fakeHost{cwd: t.TempDir(), id: "pi-1"}}
	h.b = New(Deps{AgentDir: t.TempDir(), Debug: true, Spawn: h.spawn})
	h.b.executable = "claude"
	h.b.rememberSessionCwd("pi-1", h.host.cwd)

	t.Cleanup(func() {
		h.b.killLiveQueries()
		h.b.queries.Wait()
	})

	return h
}

//nolint:ireturn // the signature is Deps.Spawn's
func (h *harness) spawn(_ context.Context, o ccproto.Options, handlers ccproto.Handlers) (ccproto.Client, error) {
	c := &fakeClient{
		opts: o, handlers: handlers, frames: make(chan json.RawMessage), written: make(chan ccproto.UserMessage, 16),
		ended: make(chan struct{}), done: make(chan struct{}),
	}

	h.mu.Lock()
	h.spawns = append(h.spawns, c)
	n := len(h.spawns) - 1
	h.mu.Unlock()

	go h.script(n, c)

	return c, nil
}

func (h *harness) client(n int) *fakeClient {
	h.mu.Lock()
	defer h.mu.Unlock()

	if n >= len(h.spawns) {
		h.t.Fatalf("spawn %d never happened", n)
	}

	return h.spawns[n]
}

// turn runs one provider call and returns the final message of its stream.
func (h *harness) turn(ctx context.Context, messages ...map[string]any) map[string]any {
	h.t.Helper()

	model := map[string]any{"id": "claude-opus-4-8", "api": "a", "provider": "claude", "reasoning": true}
	piContext := map[string]any{
		"messages": messages,
		"tools":    []any{map[string]any{"name": "read", "parameters": map[string]any{"type": "object"}}},
	}

	stream, err := h.b.StreamSimple(ctx, h.host, model, piContext, map[string]any{"sessionId": "pi-1"})
	if err != nil {
		h.t.Fatal(err)
	}

	result := make(chan map[string]any, 1)

	go func() { result <- stream.Result() }()

	select {
	case r := <-result:
		return r
	case <-time.After(20 * time.Second):
		h.t.Fatal("the stream never ended")

		return nil
	}
}

func user(text string) map[string]any { return map[string]any{"role": "user", "content": text} }

func streamEvent(event map[string]any) map[string]any {
	return map[string]any{"type": "stream_event", "event": event}
}

func messageStart(id string) map[string]any {
	return streamEvent(map[string]any{
		"type": "message_start", "message": map[string]any{"id": id, "usage": map[string]any{"input_tokens": 10}},
	})
}

func messageEnd(reason string) []map[string]any {
	return []map[string]any{
		streamEvent(map[string]any{
			"type": "message_delta", "delta": map[string]any{"stop_reason": reason},
			"usage": map[string]any{"output_tokens": 5},
		}),
		streamEvent(map[string]any{"type": "message_stop"}),
	}
}

func assistantFrame(id, uuid string, block map[string]any) map[string]any {
	return map[string]any{
		"type": "assistant", "parent_tool_use_id": nil, "uuid": uuid,
		"message": map[string]any{"id": id, "content": []any{block}},
	}
}

// reply plays a whole text message and the result that closes the turn.
func (c *fakeClient) reply(id, text string) {
	c.send(
		messageStart(id),
		streamEvent(map[string]any{
			"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "text"},
		}),
		streamEvent(map[string]any{
			"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": text},
		}),
		assistantFrame(id, "uuid-"+id, map[string]any{"type": "text", "text": text}),
		streamEvent(map[string]any{"type": "content_block_stop", "index": 0}),
	)
	c.send(messageEnd("end_turn")...)
	c.send(map[string]any{"type": "result", "subtype": "success", "result": text})
}

// textProcess answers its one prompt with text, leaving the transcript Claude Code would have written.
func (h *harness) textProcess(n int, c *fakeClient, text string) {
	<-c.written

	id := c.opts.SessionID
	if id == "" {
		id = c.opts.Resume
	}

	path := ccsession.SessionPath("", c.opts.Cwd, id)

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err == nil {
		_, statErr := os.Stat(path)
		if statErr != nil {
			err = os.WriteFile(path, nil, 0o600)
		}
	}

	if err != nil {
		h.t.Error(err)
	}

	c.send(map[string]any{"type": "system", "subtype": "init", "session_id": id})
	c.reply("m"+strconv.Itoa(n), text)
	<-c.ended
	c.exit()
}

func textOf(message map[string]any) string {
	var out strings.Builder

	for _, raw := range list(message["content"]) {
		_, _ = out.WriteString(str(obj(raw)["text"]))
	}

	return out.String()
}
