package background

import (
	"slices"
	"testing"
)

func TestRegister_DeclaresBashAndBG(t *testing.T) {
	h, _ := served(t, false)

	tools, commands := h.Registered("tools", "name"), h.Registered("commands", "name")
	if !slices.Contains(tools, "bash") || !slices.Contains(commands, "bg") {
		t.Errorf("tools = %v", h.Registered("tools", "name"))
	}

	h.Emit("session_start", map[string]any{})
	h.Emit("session_shutdown", map[string]any{})
}
