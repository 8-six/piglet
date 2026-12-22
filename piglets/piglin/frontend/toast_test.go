package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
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
		if got := toastKind(level); got != want {
			t.Errorf("kind = %q, want %q", got, want)
		}
	}
}
