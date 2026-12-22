package background

import (
	"errors"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
	"github.com/8-six/truffle/extensions/pig-durable/internal/pigmock"
)

// served registers the module on a fake PiG.
func served(t *testing.T, child bool) (*pigmock.Host, *Module) {
	t.Helper()

	pigmock.AgentDir(t)

	var m *Module

	h := pigmock.Start(t, t.TempDir(), func(e *sdk.Extension) {
		m = Register(e, &journal.Gate{}, func(sdk.Context) bool { return child })
	})
	h.Answer("getSessionID", map[string]any{"sessionId": "s1"})
	t.Cleanup(func() { shutdownJobs(m.jobs) })

	return h, m
}

func toolText(result any) string {
	s, _ := result.(string)
	if s != "" {
		return s
	}

	m, _ := result.(map[string]any)
	content, _ := m["content"].([]any)

	var b strings.Builder

	for _, raw := range content {
		block, _ := raw.(map[string]any)
		text, _ := block["text"].(string)
		_, _ = b.WriteString(text)
	}

	return b.String()
}

func TestBashTool_RunsInTheForeground(t *testing.T) {
	h, _ := served(t, false)

	result, failure := h.Tool("bash", map[string]any{"command": "echo hello"})
	if failure != "" || !strings.Contains(toolText(result), "hello") {
		t.Errorf("result = %v, %q", result, failure)
	}

	_, failure = h.Tool("bash", map[string]any{"command": "echo bad; exit 2"})
	if !strings.Contains(failure, "exited with code 2") {
		t.Errorf("failure = %q", failure)
	}

	_, failure = h.Tool("bash", map[string]any{"command": "sleep 30", "timeout": 0.1})
	if failure != errTimeout.Error() {
		t.Errorf("timeout = %q", failure)
	}

	_, failure = h.Tool("bash", map[string]any{})
	if failure != errCommand.Error() {
		t.Errorf("no command = %q", failure)
	}
}

func TestBashTool_StartsABackgroundJob(t *testing.T) {
	h, m := served(t, false)

	result, failure := h.Tool("bash", map[string]any{"command": "sleep 30", "background": true})
	if failure != "" || !strings.Contains(toolText(result), "Started background job ") {
		t.Fatalf("result = %v, %q", result, failure)
	}

	if len(m.jobs.List()) != 1 || len(h.Called("appendEntry")) == 0 {
		t.Errorf("jobs = %d, calls %v", len(m.jobs.List()), h.Methods())
	}
}

func TestBashTool_ChildrenStayInTheForeground(t *testing.T) {
	h, _ := served(t, true)

	_, failure := h.Tool("bash", map[string]any{"command": "true", "background": true})
	if !strings.Contains(failure, errChildBackground.Error()) {
		t.Errorf("failure = %q", failure)
	}
}

func TestBackgroundRequested_OnlyForTrue(t *testing.T) {
	asText, asBool := map[string]any{"background": "true"}, map[string]any{"background": true}
	if backgroundRequested(asText) || !backgroundRequested(asBool) {
		t.Error("background is misread")
	}

	var failed error = &commandError{text: "x"}

	if failed.Error() != "x" || errors.Is(failed, errTimeout) {
		t.Error("command errors are wrong")
	}
}
