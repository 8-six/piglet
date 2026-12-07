package crushask

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
)

func TestExtensionRegistersTheAskTool(t *testing.T) {
	reg := hosttest.Serve(t, Extension()).Reg

	if len(reg.Tools) != 1 || reg.Tools[0].Name != "ask" {
		t.Fatalf("tools = %+v", reg.Tools)
	}

	props := reg.Tools[0].Properties(t)
	if _, ok := props["questions"]; !ok {
		t.Errorf("ask has no questions parameter: %v", props)
	}

	if len(reg.Commands) != 0 || len(reg.Handlers) != 0 {
		t.Errorf("unexpected commands %v or handlers %v", reg.Commands, reg.Handlers)
	}
}

func TestAskOverTheWireExplainsWhyItCannotAsk(t *testing.T) {
	h := hosttest.ServeWith(t, Extension(), hosttest.Options{NoUI: true})

	invalid := h.Tool("ask", map[string]any{})
	if invalid.Error != nil || !strings.Contains(string(invalid.Result), `"is_error":true`) {
		t.Errorf("invalid arguments = %+v", invalid)
	}

	valid := map[string]any{"questions": []any{map[string]any{
		"question": "Which one?", "header": "Pick",
		"options": []any{
			map[string]any{"label": "A", "description": "first"},
			map[string]any{"label": "B", "description": "second"},
		},
	}}}

	noUI := h.Tool("ask", valid)
	if noUI.Error != nil || !strings.Contains(string(noUI.Result), "interactive") {
		t.Errorf("valid questions without a UI = %+v", noUI)
	}
}
