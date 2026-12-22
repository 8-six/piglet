package bridge

import (
	"os"
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
)

func TestTruncateRunes_CutsByRune(t *testing.T) {
	if truncateRunes("éé€", 2) != "éé" || truncateRunes("a", 2) != "a" || jsonForLog(1) != "1" {
		t.Error("log formatting is wrong")
	}
}

func TestBridge_DebugLogsOnlyWhenEnabled(t *testing.T) {
	t.Setenv("CLAUDE_BRIDGE_DEBUG_PATH", "")

	dir := t.TempDir()
	New(Deps{AgentDir: dir}).debugf("hidden")

	_, err := os.Stat(config.DebugLogPath(dir))
	if err == nil {
		t.Fatal("a log was written with debug off")
	}

	b := New(Deps{AgentDir: dir, Debug: true})
	b.debugf("shown %d", 1)

	_, onStderr := b.cliDebugOptions("tag")
	onStderr("one\r\n\ntwo\n")

	data, err := os.ReadFile(config.DebugLogPath(dir))
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"shown 1", "#1] one", "#1] two"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("log lacks %q:\n%s", want, data)
		}
	}

	b.diagDump("label", map[string]any{"k": "v"})

	diag, err := os.ReadFile(config.DiagLogPath(dir))
	if err != nil || !strings.Contains(string(diag), `"label":"label"`) {
		t.Errorf("diag = %s, %v", diag, err)
	}
}
