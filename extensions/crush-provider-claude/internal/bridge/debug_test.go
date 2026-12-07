package bridge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/config"
)

func TestDebugfWritesOnlyWhenDebuggingAndOnlyUnderTheStateFolder(t *testing.T) {
	off, _, offDir := newTestBridge(t, false)
	off.debugf("hidden %d", 1)

	_, err := os.Stat(config.DebugLogPath(offDir))
	if err == nil {
		t.Error("a bridge with debugging off wrote a log")
	}

	on, _, onDir := newTestBridge(t, true)
	on.debugf("visible %d", 2)

	log := readDebugLog(t, onDir)
	if !strings.Contains(log, "] visible 2\n") {
		t.Errorf("log = %q", log)
	}

	if want := filepath.Join(onDir, "pig-crush", "claude", "debug.log"); config.DebugLogPath(onDir) != want {
		t.Errorf("log path = %q, want %q", config.DebugLogPath(onDir), want)
	}
}

func TestCLIDebugOptionsNumberTheFilesBesideTheLog(t *testing.T) {
	off, _, _ := newTestBridge(t, false)
	if file, onStderr := off.cliDebugOptions("query"); file != "" || onStderr != nil {
		t.Errorf("debugging off gave %q", file)
	}

	b, _, agentDir := newTestBridge(t, true)

	first, onStderr := b.cliDebugOptions("query")
	second, _ := b.cliDebugOptions("query")

	if filepath.Dir(first) != config.CLIDebugLogDir(agentDir) || first == second ||
		!strings.HasSuffix(first, "-query-1.log") || !strings.HasSuffix(second, "-query-2.log") {
		t.Errorf("files %q and %q", first, second)
	}

	onStderr("one\r\ntwo\n\n")

	log := readDebugLog(t, agentDir)
	if !strings.Contains(log, "[cli-stderr query#1] one\n") || !strings.Contains(log, "[cli-stderr query#1] two\n") {
		t.Errorf("stderr lines missing from %q", log)
	}
}

func TestDiagDumpWritesOneJSONLineEvenWithDebuggingOff(t *testing.T) {
	b, _, agentDir := newTestBridge(t, false)

	b.diagDump("should_never_happen", map[string]any{"piSessionId": "pi-1"})

	data, err := os.ReadFile(config.DiagLogPath(agentDir))
	if err != nil {
		t.Fatal(err)
	}

	var entry map[string]any

	err = json.Unmarshal(data, &entry)
	if err != nil {
		t.Fatalf("%q: %v", data, err)
	}

	if entry["label"] != "should_never_happen" || entry["piSessionId"] != "pi-1" || entry["ts"] == nil {
		t.Errorf("entry = %v", entry)
	}

	if !strings.HasSuffix(string(data), "\n") || strings.Count(string(data), "\n") != 1 {
		t.Errorf("not one line: %q", data)
	}
}
