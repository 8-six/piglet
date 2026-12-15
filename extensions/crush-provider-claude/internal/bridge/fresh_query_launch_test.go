package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccproto"
)

// TestStreamSimpleBuildsProviderOptions asserts the Options reproduce the Node SDK's recorded argv, filtered env and
// initialize frame for the same inputs
// (internal/ccproto/testdata/sdk-argv-snapshot.json, entry "provider").
func TestStreamSimpleBuildsProviderOptions(t *testing.T) {
	h := newProviderHarness(t, func(d *Deps) { d.Config.Provider.ForceTwoHundredK = []string{"claude-opus-5-5"} })
	cwd := t.TempDir()
	h.host.cwd, h.host.sessionID = cwd, "pi-options"
	h.b.OnSessionStart(h.host, "startup", "")
	h.b.OnBeforeAgentStart(h.host, "SYSTEM", map[string]any{"appendSystemPrompt": "APPEND"})
	h.script(answers("cc-options", "ok"))

	model := map[string]any{"api": "anthropic-messages", "provider": "anthropic", "id": "claude-opus-5-5"}

	stream, err := h.b.StreamSimple(context.Background(), h.host, model,
		map[string]any{"systemPrompt": "SYSTEM", "messages": msgs(userMsg("hi")), "tools": []any{readTool}},
		map[string]any{"sessionId": "pi-options", "reasoning": "high"})
	if err != nil {
		t.Fatal(err)
	}

	finalOf(t, stream)

	got := h.lastSpawn().opts
	opus := "claude-opus-5-5"
	summarized := "summarized"

	want := ccproto.Options{
		Owner:      h.b,
		Executable: h.exe, Cwd: cwd, Effort: "high", Tools: []string{}, ToolsSet: true, PermissionMode: "bypassPermissions",
		IncludePartialMessages: true, SettingSourcesSet: true, SettingSources: []string{"user"},
		Settings: map[string]any{
			"autoMemoryEnabled": false, "includeGitInstructions": false, "outputStyle": "default",
			"claudeMdExcludes": []string{"**/CLAUDE.md", "**/AGENTS.md", "**/.claude/rules/**"},
		},
		SDKMcpServers: []string{"custom-tools"}, AppendSystemPrompt: "APPEND",
		ExtraArgs: []ccproto.ExtraArg{
			{Key: "model", Value: &opus},
			{Key: "replay-user-messages"},
			{Key: "strict-mcp-config"},
			{Key: "thinking-display", Value: &summarized},
		},
		// A clean start names the session the sync minted.
		SessionID: got.SessionID,
	}
	if !uuidPattern.MatchString(got.SessionID) {
		t.Fatalf("a clean start must name its session: %q", got.SessionID)
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("options\n got  %+v\n want %+v", got, want)
	}

	raw, err := os.ReadFile("../ccproto/testdata/sdk-argv-snapshot.json")
	if err != nil {
		t.Fatal(err)
	}

	var entries []struct {
		Name       string
		Argv       []string
		Env        map[string]string
		Initialize json.RawMessage
	}

	err = json.Unmarshal(raw, &entries)
	if err != nil {
		t.Fatal(err)
	}

	var snap *struct {
		Name       string
		Argv       []string
		Env        map[string]string
		Initialize json.RawMessage
	}
	for i := range entries {
		if entries[i].Name == "provider" {
			snap = &entries[i]
		}
	}

	if snap == nil {
		t.Fatal("no provider entry in the snapshot")
	}

	argv := ccproto.BuildArgs(got)
	// settingSources:["user"] postdates the snapshot (pi-claude-bridge #198); the want above pins it.
	argv = slices.DeleteFunc(
		argv, func(a string) bool { return a == "--setting-sources=user" || strings.HasPrefix(a, "--session-id=") },
	)
	if len(argv) != len(snap.Argv) {
		t.Fatalf("argv\n got  %q\n want %q", argv, snap.Argv)
	}

	for i, w := range snap.Argv {
		if i > 0 && snap.Argv[i-1] == "--settings" {
			var (
				a map[string]any
				b any
			)
			if json.Unmarshal([]byte(argv[i]), &a) != nil || json.Unmarshal([]byte(w), &b) != nil {
				t.Fatalf("--settings: got %s want %s", argv[i], w)
			}
			// outputStyle postdates the snapshot (pi-claude-bridge 5c4a268); TestStreamSimpleBuildsProviderOptions pins
			// it above.
			delete(a, "outputStyle")

			if !reflect.DeepEqual(any(a), b) {
				t.Errorf("--settings: got %s want %s", argv[i], w)
			}
		} else if argv[i] != w {
			t.Errorf("argv[%d] = %q, want %q", i, argv[i], w)
		}
	}

	env := map[string]string{}

	for _, kv := range ccproto.BuildEnv(nil, got) {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	// The recorder builds env without process.env, where the TypeScript bridge sets this one.
	delete(env, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC")

	for _, k := range ccproto.EnvAddedAfterSnapshot {
		delete(env, k)
	}

	if !reflect.DeepEqual(env, snap.Env) {
		t.Errorf("env\n got  %v\n want %v", env, snap.Env)
	}

	var wantInit bytes.Buffer

	err = json.Compact(&wantInit, snap.Initialize)
	if err != nil {
		t.Fatal(err)
	}

	if init := ccproto.BuildInitialize(got, "<id>"); !bytes.Equal(init, wantInit.Bytes()) {
		t.Errorf("initialize\n got  %s\n want %s", init, wantInit.Bytes())
	}
}

func TestStreamSimpleOptionsVariants(t *testing.T) {
	t.Run("strictMcpConfig false drops the flag, no tools means no SDK MCP server, no effort means no thinking display",
		func(
			t *testing.T,
		) {
			off := false
			h := newProviderHarness(t, func(d *Deps) { d.Config.Provider.StrictMcpConfig = &off })
			h.script(answers("cc-variants", "ok"))
			finalOf(t, h.call(context.Background(), "pi-variants", msgs(userMsg("hi"))))

			o := h.lastSpawn().opts
			for _, a := range o.ExtraArgs {
				if a.Key == "strict-mcp-config" || a.Key == "thinking-display" {
					t.Fatalf("unexpected extra arg %s", a.Key)
				}
			}

			if o.SDKMcpServers != nil || o.Effort != "" || h.lastSpawn().handlers.OnMcpMessage != nil {
				t.Fatalf("options = %+v", o)
			}
		})
	t.Run("webTools hands Claude Code its web tools, and only the ones pi offers", func(t *testing.T) {
		h := newProviderHarness(t, webToolsOn)
		h.script(answers("cc-web", "ok"))
		finalOf(t, h.call(context.Background(), "pi-web", msgs(userMsg("hi")), readTool, webFetchTool))

		if o := h.lastSpawn().opts; !o.ToolsSet || !reflect.DeepEqual(o.Tools, []string{"WebFetch"}) {
			t.Fatalf("tools = %v (set=%t)", o.Tools, o.ToolsSet)
		}
	})
	t.Run("the session the sync resumes is passed to Claude Code", func(t *testing.T) {
		h := newProviderHarness(t, nil)
		h.script(answers("cc-first", "one"))
		finalOf(t, h.call(context.Background(), "pi-resume", msgs(userMsg("hi"))))
		first := ccSession(h.lastSpawn())
		h.script(answers("cc-second", "two"))
		finalOf(t, h.call(context.Background(), "pi-resume", msgs(userMsg("hi"), sayMsg("one"), userMsg("again"))))

		if got := h.lastSpawn().opts; got.Resume != first || got.SessionID != "" || got.ForkSession {
			t.Fatalf("an unchanged history reuses the session: %+v", got)
		}
	})
	t.Run("debug adds the CLI debug file and forwards stderr lines into the bridge log", func(t *testing.T) {
		h := newProviderHarness(t, func(d *Deps) { d.Debug = true })
		h.script(answers("cc-debug", "ok"))
		finalOf(t, h.call(context.Background(), "pi-debug", msgs(userMsg("hi"))))

		s := h.lastSpawn()
		if s.opts.DebugFile == "" {
			t.Fatal("no debug file")
		}

		s.handlers.OnStderr("first line\r\nsecond line\n")

		log := readDebugLog(t, h.agentDir)
		if !strings.Contains(log, "[cli-stderr provider#1] first line") || !strings.Contains(
			log, "[cli-stderr provider#1] second line",
		) {
			t.Fatalf("log:\n%s", log)
		}
	})
	t.Run("a model whose id carries the long-context policy is sent with it", func(t *testing.T) {
		h := newProviderHarness(t, nil)
		h.script(answers("cc-long", "ok"))

		model := map[string]any{"api": "anthropic-messages", "provider": "anthropic", "id": "claude-opus-5-5"}
		stream, _ := h.b.StreamSimple(
			context.Background(),
			h.host,
			model,
			map[string]any{"messages": msgs(userMsg("hi"))},
			map[string]any{"sessionId": "pi-long"},
		)
		finalOf(t, stream)

		if v := h.lastSpawn().opts.ExtraArgs[0].Value; v == nil || *v != "claude-opus-5-5[1m]" {
			t.Fatalf("model arg = %v", v)
		}
	})
}

// TestStreamSimpleHonoursAnAbortWhileClaudeCodeStarts: Claude Code that never answers initialize (user SessionStart
// hooks can take seconds) must not hold the turn past an abort.
func TestStreamSimpleHonoursAnAbortWhileClaudeCodeStarts(t *testing.T) {
	fake := newFakeClaude(t, "FAKECLAUDE_STALL_INIT=1")
	h := newProviderHarness(t, func(d *Deps) { d.Spawn = fake.spawn })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	streams := make(chan *sdk.ModelEventStream, 1)
	go func() { streams <- h.call(ctx, "pi-startup-abort", msgs(userMsg("hi"))) }()

	fake.awaitLaunch(t)
	cancel()

	stream := receive(t, streams, "StreamSimple to return after the abort")
	if reply := finalOf(t, stream); reply["stopReason"] != "aborted" || reply["errorMessage"] != "Operation aborted" {
		t.Fatalf("reply = %v", reply)
	}

	if len(h.b.liveContexts()) != 0 {
		t.Fatal("an aborted start-up left a live query behind")
	}
}

// TestFastModeReachesClaudeCodeSettingsAndTogglesPerTurn pins provider.fastMode and SetFastMode: each turn spawns
// Claude Code with the mode current at that turn.
func TestFastModeReachesClaudeCodeSettingsAndTogglesPerTurn(t *testing.T) {
	on := true
	h := newProviderHarness(t, func(d *Deps) { d.Config.Provider.FastMode = &on })
	cwd := t.TempDir()
	h.host.cwd, h.host.sessionID = cwd, "pi-fast"
	h.b.OnSessionStart(h.host, "startup", "")
	h.b.OnBeforeAgentStart(h.host, "SYSTEM", nil)

	model := map[string]any{"api": "anthropic-messages", "provider": "anthropic", "id": "claude-opus-5-5"}

	turn := func(id string, history ...map[string]any) any {
		h.script(answers(id, "ok"))

		stream, err := h.b.StreamSimple(context.Background(), h.host, model,
			map[string]any{"systemPrompt": "SYSTEM", "messages": msgs(history...)}, map[string]any{"sessionId": "pi-fast"})
		if err != nil {
			t.Fatal(err)
		}

		finalOf(t, stream)

		return h.lastSpawn().opts.Settings["fastMode"]
	}
	if got := turn("cc-fast-1", userMsg("hi")); got != true {
		t.Fatalf("fastMode with provider.fastMode=true = %v, want true", got)
	}

	h.b.SetFastMode(false)

	if got := turn("cc-fast-2", userMsg("hi"), sayMsg("ok"), userMsg("again")); got != nil {
		t.Fatalf("fastMode after SetFastMode(false) = %v, want absent", got)
	}
}
