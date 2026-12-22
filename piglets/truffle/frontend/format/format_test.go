package format

import (
	"testing"
	"time"
)

func TestShort_Formats(t *testing.T) {
	tokens := map[int]string{0: "0", 950: "950", 1200: "1.2k", 12300: "12.3k", 127000: "127k", 1200000: "1.2M"}

	for n, want := range tokens {
		if got := Tokens(n); got != want {
			t.Errorf("Tokens(%d) = %q, want %q", n, got, want)
		}
	}

	bytes := map[int64]string{306: "306 B", 1536: "1.5 KiB", 5300: "5.2 KiB", 1572864: "1.5 MiB"}

	for n, want := range bytes {
		if got := Bytes(n); got != want {
			t.Errorf("Bytes(%d) = %q, want %q", n, got, want)
		}
	}

	durations := map[time.Duration]string{
		0: "<1s", 400 * time.Millisecond: "<1s", 3 * time.Second: "3s",
		80 * time.Second: "1m 20s", 2 * time.Hour: "2h", 2*time.Hour + 5*time.Minute: "2h 5m",
	}

	for d, want := range durations {
		if got := Duration(d); got != want {
			t.Errorf("Duration(%s) = %q, want %q", d, got, want)
		}
	}

	if got := Percent(0.4); got != "<1%" {
		t.Errorf("Percent(0.4) = %q", got)
	}

	if got := Percent(47.6); got != "48%" {
		t.Errorf("Percent(47.6) = %q", got)
	}

	if got := Speed(146.4); got != "146 tok/s" {
		t.Errorf("Speed = %q", got)
	}
}
