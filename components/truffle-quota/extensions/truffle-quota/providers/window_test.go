package providers

import (
	"testing"
	"time"
)

func TestWindowLabel_NamesTheLength(t *testing.T) {
	t.Parallel()

	for seconds, want := range map[int64]string{
		0: "x", Week: "Weekly", 3 * Day: "3d", 5 * Hour: "5h", 90: "90s", 120: "2m",
	} {
		if got := WindowLabel(seconds, "x"); got != want {
			t.Errorf("WindowLabel(%d) = %q, want %q", seconds, got, want)
		}
	}
}

func TestResetAt_PrefersTheAbsoluteTime(t *testing.T) {
	t.Parallel()

	now := time.Unix(100, 0)
	if ResetAt(5, 7, now) != 5 || ResetAt(0, 7, now) != 107 || ResetAt(0, 0, now) != 0 {
		t.Error("wrong reset time")
	}

	if UsedPercent(1, 0) != 0 || UsedPercent(3, 2) != 100 || UsedPercent(1, 4) != 25 {
		t.Error("wrong percent")
	}
}
