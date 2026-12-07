package crushproviderclaude

import (
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// A context that is gone (the session was replaced) panics in the SDK; the host must swallow that, since a notice must
// never fail a turn.
func TestHostSwallowsAStaleContext(t *testing.T) {
	h := host{ctx: sdk.Context{}}

	h.Notify("hello", "info")
	h.SetStatus("key", "text")
	h.ClearStatus("key")

	if mode := h.Mode(); mode != "" {
		t.Errorf("Mode = %q, want \"\" for a stale context", mode)
	}
}

func TestHostOutsideAHostHasNoDirectories(t *testing.T) {
	h := host{}

	if h.AgentDir() != "" || h.ConfigDirName() != "" {
		t.Errorf("agent dir %q, config dir name %q", h.AgentDir(), h.ConfigDirName())
	}
}
