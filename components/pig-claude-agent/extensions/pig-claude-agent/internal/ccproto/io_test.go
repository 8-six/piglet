package ccproto

import (
	"syscall"
	"testing"
)

func TestCompleteRunes_HoldsBackASplitRune(t *testing.T) {
	euro := "€"

	for in, want := range map[string]int{"": 0, "ab": 2, "a" + euro: 4, "a" + euro[:2]: 1, "a" + euro[:1]: 1} {
		if got := completeRunes([]byte(in)); got != want {
			t.Errorf("completeRunes(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestSignalName_Names(t *testing.T) {
	if signalName(syscall.SIGKILL) != "SIGKILL" || signalName(syscall.SIGUSR1) != "10" {
		t.Errorf("names = %q %q", signalName(syscall.SIGKILL), signalName(syscall.SIGUSR1))
	}
}
