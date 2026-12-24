package frontend

import (
	"slices"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/modelpicker"
)

func TestRunCommand_OpensOrSends(t *testing.T) {
	s, h := testSession(t)
	withEditor(s, "")
	writeLive(t, `{"todos":[{"content":"a"}]}`)
	s.runCommand("prune-now")
	s.runCommand(paletteTodo)

	if !slices.Equal(h.sent, []string{"/prune now"}) || !s.workOpen || s.page() != pageTodos {
		t.Errorf("sent = %q, page = %q", h.sent, s.page())
	}

	for id := range commandActions() {
		if _, ok := paletteFind(id); !ok {
			t.Errorf("%q is not listed", id)
		}
	}
}

func TestSendCommand_NeedsAnEditorThatTakesInput(t *testing.T) {
	s, h := testSession(t)
	s.sendCommand("/x")
	s.stepModel(1)

	if len(h.sent) != 0 || lastToast(s).level != fe.ToastError {
		t.Errorf("sent = %q", h.sent)
	}
}

func TestStepModel_WaitsForTheList(t *testing.T) {
	s, h := testSession(t)
	withEditor(s, "")

	s.live.state.Models = &modelpicker.List{Current: "p/b", Partial: true}
	s.stepModel(1)

	if len(h.sent) != 0 || lastToast(s).text != "" {
		t.Errorf("sent = %q, toast = %q; want to wait", h.sent, lastToast(s).text)
	}

	withModels(s)
	s.modelsRead("")
	s.modelsRead("")

	if !slices.Equal(h.sent, []string{"/model p/a"}) {
		t.Errorf("sent = %q", h.sent)
	}
}

func TestPaletteCommand_AvailableWhenRegistered(t *testing.T) {
	c := paletteCommand{Send: "/prune on"}
	if !c.available(nil) || !c.available([]string{"prune"}) || c.available([]string{"x"}) {
		t.Error("availability is wrong")
	}
}
