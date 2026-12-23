package pigclaudeagent

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestBeforeAgentStartInput_ReadsPromptAndSections(t *testing.T) {
	sections := sdk.SystemPromptSections{{Name: "b", Value: "2"}, {Name: "a", Value: "1"}}

	for _, raw := range []any{sections, &sections} {
		prompt, options := beforeAgentStartInput(map[string]any{
			"systemPrompt": "p", "systemPromptOptions": map[string]any{"sections": raw},
		})
		got := orderedSections(sections)

		if prompt != "p" || options["sections"] == nil || got[0].Name != "b" {
			t.Errorf("input = %q, %v", prompt, options)
		}
	}

	prompt, options := beforeAgentStartInput(map[string]any{"systemPrompt": (*sdk.SystemPrompt)(nil)})
	if prompt != "" || options != nil {
		t.Errorf("nil prompt = %q, %v", prompt, options)
	}
}

func TestCompactTag_NamesMissingValues(t *testing.T) {
	got := compactTag(map[string]any{"reason": nil})
	if got != "session_compact:null:willRetry=undefined" {
		t.Errorf("tag = %q", got)
	}
}

func TestDefaultBashTimeout_OnlyForClaudeForegroundBash(t *testing.T) {
	event := func(tool string, input map[string]any) map[string]any {
		return map[string]any{"toolName": tool, "input": input}
	}

	in := map[string]any{}
	if !defaultBashTimeout(event("bash", in), ProviderID) || in["timeout"] != bashTimeout {
		t.Errorf("input = %v", in)
	}

	for _, data := range []map[string]any{
		event("read", map[string]any{}),
		event("bash", map[string]any{"timeout": 1}),
		event("bash", map[string]any{"run_in_background": true}),
		event("bash", nil),
	} {
		if defaultBashTimeout(data, ProviderID) {
			t.Errorf("%v got a timeout", data)
		}
	}

	if defaultBashTimeout(event("bash", map[string]any{}), "other") {
		t.Error("another provider got a timeout")
	}
}

func TestEndProbes_ActsOnlyWhenPiGQuits(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	c := newPlanCache(claudeSaying(t, "x"), filepath.Join(t.TempDir(), "plans.json"))

	exe := filepath.Join(t.TempDir(), "claude")
	c.provider.PathToClaudeCodeExecutable = &exe

	//nolint:gosec // G306: the test runs it
	err := os.WriteFile(exe, []byte("#!/bin/sh\n: > '"+started+"'; sleep 2\necho '{\"subscriptionType\":\"max\"}'\n"),
		0o700)
	if err != nil {
		t.Fatal(err)
	}

	for reason, want := range map[string]string{"new": "max", "quit": ""} {
		_ = os.Remove(started) // absent the first time

		plan := make(chan string, 1)

		go func() {
			got, _ := c.detect(reason)
			plan <- got
		}()

		for range 200 {
			_, err = os.Stat(started)
			if err == nil {
				break
			}

			time.Sleep(10 * time.Millisecond)
		}

		_, _ = endProbes()(sdk.Context{}, map[string]any{"reason": reason}) // it never fails

		if got := <-plan; got != want {
			t.Errorf("%s: plan = %q, want %q", reason, got, want)
		}
	}

	if _, stored := c.stored()["quit"]; stored {
		t.Error("the interrupted check was stored")
	}
}
