package agents

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
	"github.com/8-six/truffle/extensions/pig-durable/internal/permission"
	"github.com/8-six/truffle/extensions/pig-durable/internal/pigmock"
	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
)

type served struct {
	*pigmock.Host

	a   *agents
	dir string
}

// serve registers the extension on a fake PiG with a UI, in an empty agent directory and working directory.
func serve(t *testing.T) served {
	t.Helper()

	dir := pigmock.AgentDir(t)
	cwd := t.TempDir()
	t.Chdir(cwd)

	var a *agents

	h := pigmock.Start(t, cwd, func(e *sdk.Extension) {
		a = newAgents()
		a.gate = &journal.Gate{}
		e.RegisterTool(agentTool(a))
		e.OnEvent(sdk.EventSessionStart, sessionStart(a))
		e.OnEvent(sdk.EventBeforeAgentStart, beforeAgentStart(a))
		e.OnEvent("tool_call", toolCall(a))
		e.OnEvent("tool_execution_start", toolExecutionStart(a))
		e.OnEvent("session_shutdown", sessionShutdown(a))

		for name, handler := range map[string]sdk.CommandFunc{
			SwitchCommand: switchCommand(a), StopCommand: stopCommand(a), CleanCommand: cleanCommand(a),
			ReloadCommand: reloadCommand(a), BackgroundCommand: backgroundCommand(a),
		} {
			e.Command(name, "", handler)
		}
	})
	h.Answer("getSessionID", map[string]any{"sessionId": "main"})
	h.Answer("getThinkingLevel", map[string]any{"level": "low"})
	h.Answer("getActiveTools", map[string]any{"tools": []string{"read"}})
	h.Answer("getAllTools", map[string]any{"tools": []map[string]any{{"name": "read"}}})
	h.Answer("getSystemPrompt", map[string]any{"prompt": "base"})

	return served{Host: h, a: a, dir: dir}
}

func TestAgents_BaseConfigIsReadAgainWhenTheFileChanges(t *testing.T) {
	dir := pigmock.AgentDir(t)
	a := &agents{}

	_, fresh, err := a.baseConfig()
	if err != nil || !fresh {
		t.Fatalf("first read: %v, %v", fresh, err)
	}

	_, fresh, err = a.baseConfig()
	if err != nil || fresh {
		t.Errorf("unchanged file: %v, %v", fresh, err)
	}

	path := permission.Path(dir)

	err = os.MkdirAll(filepath.Dir(path), 0o750)
	if err == nil {
		err = os.WriteFile(path, []byte("{"), 0o600)
	}

	if err != nil {
		t.Fatal(err)
	}

	_, fresh, err = a.baseConfig()
	if err == nil || !fresh {
		t.Errorf("broken file: %v, %v", fresh, err)
	}
}

func TestAgents_ChildOfReadsTheHandoffOnce(t *testing.T) {
	s := serve(t)

	err := subagent.WriteHandoff(s.a.registry.HandoffDir, "child", subagent.Handoff{RunID: "r", Depth: 1})
	if err != nil {
		t.Fatal(err)
	}

	s.Answer("getSessionID", map[string]any{"sessionId": "child"})

	for range 2 {
		s.Command(BackgroundCommand, "")
	}

	h := s.a.handoffs["child"]
	if h == nil || h.RunID != "r" {
		t.Fatalf("handoff = %+v", h)
	}

	if _, ok := s.a.context(); ok {
		t.Error("a child's context became the main one")
	}
}
