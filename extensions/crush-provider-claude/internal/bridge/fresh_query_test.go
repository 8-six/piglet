package bridge

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/config"
)

func TestStreamSimpleRunsClaudeCodeInTheCwdRegisteredAtSessionStart(t *testing.T) {
	h := newProviderHarness(t, nil)
	cwd := t.TempDir()
	h.host.cwd, h.host.sessionID = cwd, "s-web"
	h.b.OnSessionStart(h.host, "startup", "")
	h.script(answers("cc-web", "ok"))
	finalOf(t, h.call(context.Background(), "s-web", msgs(userMsg("hi"))))

	if got := h.lastSpawn().opts.Cwd; got != cwd {
		t.Fatalf("cwd = %q, want %q", got, cwd)
	}
}

func TestTranscriptContextResolvesAgainstTheRecordedPrompt(t *testing.T) {
	transcript := func(sections map[string]any) []map[string]any {
		return msgs(
			map[string]any{
				"role":      "system",
				"content":   "",
				"timestamp": 0,
				"toolsAdded": []any{
					map[string]any{
						"name": "read", "description": "", "parameters": map[string]any{"type": "object", "properties": map[string]any{}},
					},
				},
			},
			map[string]any{"role": "system", "content": "", "timestamp": 0, "sections": sections},
			map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": "go"}}, "timestamp": 0},
		)
	}
	sections := map[string]any{"preamble": "P", "tools": "T", "cwd": "/w"}

	t.Run("the replayed prompt is the capture key, so the turn starts", func(t *testing.T) {
		h := newProviderHarness(t, nil)
		h.host.setPrompt("P\n\nT\n\n/w")
		h.b.OnAgentStart(h.host)
		h.script(answersPrompt("cc-transcript", "ok"))
		stream, _ := h.b.StreamSimple(
			context.Background(),
			h.host,
			testModel,
			map[string]any{"messages": transcript(sections)},
			map[string]any{"sessionId": "pi-transcript"},
		)

		reply := finalOf(t, stream)
		if len(h.spawns()) != 1 {
			t.Fatalf("spawns = %d, reply = %v", len(h.spawns()), reply)
		}

		if got := firstPrompt(t, h.lastSpawn()); got != "go" {
			t.Fatalf("prompt = %q", got)
		}

		if len(h.lastSpawn().opts.SDKMcpServers) != 1 {
			t.Fatal("the transcript's tool set must reach the MCP server")
		}
	})

	t.Run("a prompt no boundary recorded fails the turn", func(t *testing.T) {
		h := newProviderHarness(t, nil)
		h.host.setPrompt("P\n\n/w")
		h.b.OnAgentStart(h.host)
		stream, _ := h.b.StreamSimple(
			context.Background(),
			h.host,
			testModel,
			map[string]any{"messages": transcript(sections)},
			map[string]any{"sessionId": "pi-transcript"},
		)

		reply := finalOf(t, stream)
		if reply["stopReason"] != "error" || !strings.Contains(
			str(reply["errorMessage"]), "prompt-capture: no capture",
		) || len(h.spawns()) != 0 {
			t.Fatalf("reply = %v", reply)
		}
	})
}

// The empty-prompt diagnostic carries the TypeScript's fields, so its diag parsers read it.
func TestEmptyPromptDiagnosticCarriesTheTypeScriptFields(t *testing.T) {
	h := newProviderHarness(t, nil)
	h.script(answers("cc-empty", "ok"))
	finalOf(t, h.call(context.Background(), "pi-empty", msgs(userMsg("hi"), sayMsg("hello"))))

	diag, err := os.ReadFile(config.DiagLogPath(h.agentDir))
	if err != nil {
		t.Fatal(err)
	}

	for _, field := range []string{
		`"label":"empty_prompt"`,
		`"lastMsgRole":"assistant"`,
		`"isReentrant":false`,
		`"activeQueryExists":false`,
		`"sharedSession":`,
		`"messageRoles":"[0]user [1]assistant"`,
	} {
		if !strings.Contains(string(diag), field) {
			t.Errorf("diag lacks %s:\n%s", field, diag)
		}
	}
}
