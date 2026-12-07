package agents

import (
	"testing"
	"time"
)

func TestTokensAndModelName(t *testing.T) {
	for n, want := range map[int]string{0: "", 512: "512", 12_300: "12.3k", 1_200_000: "1.2M"} {
		if got := Tokens(n); got != want {
			t.Errorf("Tokens(%d) = %q, want %q", n, got, want)
		}
	}

	if got := ModelName("anthropic/claude-sonnet-5-5", "high"); got != "claude-sonnet-5-5·High" {
		t.Errorf("ModelName = %q", got)
	}

	if got := ModelName("", "off"); got != "default" {
		t.Errorf("inherited = %q", got)
	}
}

func TestPluralAndDuration(t *testing.T) {
	if Plural(1, "run") != "1 run" || Plural(0, "run") != "0 runs" || Plural(3, "turn") != "3 turns" {
		t.Error("Plural")
	}

	for d, want := range map[time.Duration]string{
		0: "0s", 45 * time.Second: "45s", 192 * time.Second: "3m12s", time.Hour + 5*time.Minute: "1h05m",
		59*time.Second + 600*time.Millisecond: "1m00s",
	} {
		if got := Duration(d); got != want {
			t.Errorf("Duration(%v) = %q, want %q", d, got, want)
		}
	}
}
