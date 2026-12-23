package rowtext

import (
	"strings"
	"testing"
	"time"
)

func TestCount_UsesLowercaseKAndDropsZeroTenths(t *testing.T) {
	cases := map[int]string{
		0: "0", 950: "950", 1000: "1k", 1500: "1.5k", 127000: "127k", 200000: "200k", 1200000: "1.2M",
	}

	for n, want := range cases {
		if got := Count(n); got != want {
			t.Errorf("Count(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestAge_ShortForms(t *testing.T) {
	now := time.Unix(1<<30, 0)
	day := hoursInDay * time.Hour

	for d, want := range map[time.Duration]string{
		time.Second: "now", 5 * time.Minute: "5m", 3 * time.Hour: "3h", 3 * day: "3d", 21 * day: "3w",
	} {
		if got := Age(now, now.Add(-d)); got != want {
			t.Errorf("Age(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestWrap_KeepsTheOrderAroundALongWord(t *testing.T) {
	t.Parallel()

	if got := strings.Join(Wrap("1h (default) now", 6), "|"); got != "1h|(defau|lt)|now" {
		t.Errorf("rows = %q", got)
	}
}
