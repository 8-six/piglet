package bridge

import (
	"os"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/config"
)

func TestLogServedContextWindowNamesEachServedModel(t *testing.T) {
	b, _, agentDir := newTestBridge(t, true)

	frame := map[string]any{"modelUsage": map[string]any{
		"served-b": map[string]any{"contextWindow": 200000},
		"served-a": map[string]any{},
	}}
	b.logServedContextWindow("result", frame, map[string]any{"contextWindow": 1000000})

	raw, err := os.ReadFile(config.DebugLogPath(agentDir))
	if err != nil {
		t.Fatal(err)
	}

	log := string(raw)
	if strings.Index(log, "servedModel=served-a") > strings.Index(log, "servedModel=served-b") || !strings.Contains(log,
		"contextWindow=200000") {
		t.Fatalf("debug log = %q, want served-a before served-b and the served window", log)
	}
}

func TestRecordUsageWritesTheUsageToTheOutput(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	out := map[string]any{}
	in, outTokens := 10, 5

	b.recordUsage(out, SdkUsage{InputTokens: &in, OutputTokens: &outTokens}, map[string]any{"id": "m"})

	usage := obj(out["usage"])
	if usage == nil || intOf(usage["input"]) != 10 || intOf(usage["output"]) != 5 {
		t.Fatalf("usage = %v, want input 10 and output 5", usage)
	}
}
