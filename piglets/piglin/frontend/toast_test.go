package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/chat"
)

func TestToast_ShowsItsLevel(t *testing.T) {
	s, _ := testSession(t)
	s.showLevelToast("a", fe.ToastInfo)
	s.showLevelToast("b", fe.ToastWarning)

	if s.mouse.toast != "b" || s.mouse.toastSeq != 2 {
		t.Errorf("toast = %q", s.mouse.toast)
	}

	for level, want := range map[fe.ToastLevel]string{
		fe.ToastInfo: "info", fe.ToastWarning: "warning", fe.ToastError: "error",
	} {
		if got := toastKind("Saved", level); got != want {
			t.Errorf("kind = %q, want %q", got, want)
		}
	}
}

func TestToastKind_NothingThereIsNeutral(t *testing.T) {
	for _, text := range []string{"No list yet", "Nothing to prune."} {
		if got := toastKind(text, fe.ToastInfo); got != "note" {
			t.Errorf("%q = %q", text, got)
		}
	}
}

func TestSurfaceNotice_ToastsOnceBeforeTheChatStarts(t *testing.T) {
	s, _ := testSession(t)
	op := fe.Op{ID: "w", Node: fe.Toast{Source: "ext", Level: fe.ToastWarning, Lines: []string{" bad ", "thing"}}}
	s.surfaceNotice(op)

	if s.mouse.toast != "bad thing" || s.mouse.seenToasts["w"] == "" {
		t.Errorf("toast = %q", s.mouse.toast)
	}

	s.mouse.toast = ""
	s.surfaceNotice(op)

	if s.mouse.toast != "" {
		t.Error("the toast showed twice")
	}
}

func TestSurfaceNotice_ShowsEachModeChange(t *testing.T) {
	s, _ := testSession(t)

	for _, mode := range []string{"plan", "explore", "plan"} { // PiG reuses the notice's ID
		s.surfaceNotice(fe.Op{ID: "n", Node: fe.Toast{Source: "pig-durable", Level: fe.ToastInfo, Text: "Mode: " + mode}})

		if s.mouse.toast != "Mode: "+mode {
			t.Errorf("toast = %q, want %s", s.mouse.toast, mode)
		}
	}
}

func TestSurfaceNotice_LeavesTheModelToTheBorder(t *testing.T) {
	s, _ := testSession(t)
	s.surfaceNotice(fe.Op{ID: "n", Node: fe.Toast{Source: chat.HostSource, Level: fe.ToastInfo, Text: "Model: m-1"}})

	if s.mouse.toast != "" {
		t.Errorf("toast = %q", s.mouse.toast)
	}
}
