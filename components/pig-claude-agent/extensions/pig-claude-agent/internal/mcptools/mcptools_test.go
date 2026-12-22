package mcptools

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

var errBoom = errors.New("boom")

func server(t *testing.T) *Server {
	t.Helper()

	object := map[string]any{"type": "object"}

	s, err := NewServer("pi", []ToolDef{
		{
			Name: "echo", Description: "echoes", InputSchema: object,
			Handler: func(_ context.Context, id string, _ map[string]any) (convert.McpResult, error) {
				return convert.McpResult{Content: convert.McpContent{map[string]any{"type": "text", "text": id}}}, nil
			},
		},
		{
			Name: "fail", InputSchema: object,
			Handler: func(context.Context, string, map[string]any) (convert.McpResult, error) {
				return convert.McpResult{}, errBoom
			},
		},
		{Name: "bare", InputSchema: object},
	})
	if err != nil {
		t.Fatal(err)
	}

	return s
}

func TestNewServer_RejectsNonObjectSchemas(t *testing.T) {
	for _, schema := range []map[string]any{nil, {"type": "string"}} {
		_, err := NewServer("pi", []ToolDef{{Name: "x", InputSchema: schema}})
		if err == nil || !strings.HasPrefix(err.Error(), "x: ") {
			t.Errorf("schema %v: %v", schema, err)
		}
	}
}

func TestServer_Handle(t *testing.T) {
	s := server(t)

	tests := []struct{ in, want string }{
		{`{"id":1,"method":"ping"}`, `"result":{}`},
		{`{"id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`, `"protocolVersion":"2024-11-05"`},
		{`{"id":1,"method":"initialize","params":{"protocolVersion":"1999"}}`, `"protocolVersion":"2025-11-25"`},
		{`{"id":1,"method":"tools/list"}`, `"name":"echo"`},
		{`{"id":1,"method":"nope"}`, `"code":-32601`},
		{`{"id":1,"method":"tools/call","params":{}}`, `"code":-32602`},
		{`{"id":1,"method":"tools/call","params":{"name":"zz"}}`, `Unknown tool: zz`},
		{`{"id":1,"method":"tools/call","params":{"name":"echo"}}`, `missing _meta`},
		{
			`{"id":1,"method":"tools/call","params":{"name":"echo","_meta":{"claudecode/toolUseId":"tu_1"}}}`,
			`"text":"tu_1"`,
		},
		{`{"id":1,"method":"tools/call","params":{"name":"fail","_meta":{"claudecode/toolUseId":"a"}}}`, `boom`},
		{`{"id":1,"method":"tools/call","params":{"name":"bare","_meta":{"claudecode/toolUseId":"a"}}}`, `no handler`},
	}
	for _, tt := range tests {
		reply, ok, err := s.Handle(t.Context(), []byte(tt.in))
		if err != nil || !ok || !strings.Contains(string(reply), tt.want) {
			t.Errorf("%s\n  = %s, %v, %v; want %s", tt.in, reply, ok, err, tt.want)
		}
	}
}

func TestServer_HandleStaysQuiet(t *testing.T) {
	s := server(t)

	for _, in := range []string{`{"method":"notifications/initialized"}`, `{"id":1,"result":{}}`} {
		_, ok, err := s.Handle(t.Context(), []byte(in))
		if ok || err != nil {
			t.Errorf("%s answered: %v", in, err)
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, ok, err := s.Handle(ctx, []byte(`{"id":1,"method":"ping"}`))
	if ok || err != nil {
		t.Errorf("a cancelled call answered: %v", err)
	}

	_, _, err = s.Handle(t.Context(), []byte("{"))
	if err == nil {
		t.Error("broken JSON was accepted")
	}
}
