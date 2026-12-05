package frontend

import (
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestToastReplacesTheOneShowing(t *testing.T) {
	s := &session{}

	s.showToast("Copied to clipboard")
	first := s.mouse.toastTimer

	s.showLevelToast("Cannot open skill x", fe.ToastError)

	if s.mouse.toast != "Cannot open skill x" || s.mouse.toastLevel != fe.ToastError {
		t.Errorf("toast = %q level %v, want the second one alone", s.mouse.toast, s.mouse.toastLevel)
	}

	if s.mouse.toastTimer == first {
		t.Error("the second toast kept the first one's clock")
	}

	if first.Stop() {
		t.Error("the first toast's clock was still running")
	}

	s.mouse.toastTimer.Stop()
}
