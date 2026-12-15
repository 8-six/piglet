package bridge

import (
	"os"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/config"
)

func TestPanicInTheResultFallbackStillEndsWithOneErrorEvent(t *testing.T) {
	h := newConsumeHarness(t)
	h.b.resultFallbackHook = func() { panic("fallback exploded") }
	h.client.emit(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": "x"})
	done := h.start()
	receive(t, done, "the consume goroutine (a held q.mu would deadlock failQuery)")

	terminal := terminalEvents(drain(h.stream))
	if len(terminal) != 1 || terminal[0]["type"] != "error" || !strings.Contains(
		str(obj(terminal[0]["error"])["errorMessage"]), "internal error",
	) {
		t.Fatalf("terminal = %v", terminal)
	}
}

// A panic in a goroutine the bridge starts would kill the fused PiG process; it becomes a debug line.
func TestKillClientContainsPanics(t *testing.T) {
	b, _, agentDir := newTestBridge(t, true)
	client := newFakeClient()
	client.onInterrupt = func() { panic("interrupt exploded") }
	client.onClose = func() { panic("close exploded") }
	b.killClient(t.Context(), client)
	waitFor(t, "both panics to be logged", func() bool {
		data, _ := os.ReadFile(config.DebugLogPath(agentDir))
		log := string(data)

		return strings.Contains(log, "killClient interrupt: recovered from panic: interrupt exploded") &&
			strings.Contains(log, "killClient close: recovered from panic: close exploded")
	})
}
