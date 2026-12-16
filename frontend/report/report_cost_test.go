package report

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestCostLines(t *testing.T) {
	c := &Cost{Input: 2_500_000, Output: 500_000, Messages: 3, InputRate: 3, OutputRate: 15}

	text := ansiPlain(strings.Join(costLines(style.Palette{}, c, 60), "\n"))
	for _, want := range []string{"2.5M × $3.00/M = $7.50", "500k × $15.00/M = $7.50", "$15.00", "3 assistant messages"} {
		if !strings.Contains(text, want) {
			t.Errorf("cost screen lacks %q:\n%s", want, text)
		}
	}

	free := ansiPlain(strings.Join(costLines(style.Palette{}, &Cost{}, 60), "\n"))
	if !strings.Contains(free, "by plan") || !strings.Contains(free, "billed by plan") {
		t.Errorf("unpriced model should read by plan:\n%s", free)
	}
}

func TestCostTextPaintsWithTheAccent(t *testing.T) {
	palette := style.Palette{style.Primary: "#aa00ff", style.FgSubtle: "#888888"}

	priced := &Cost{Output: 1_000_000, OutputRate: 2}
	if got := costText(palette, priced); !strings.Contains(got, "$2.00") ||
		!strings.Contains(got, "\x1b[38;2;170;0;255m") {
		t.Errorf("costText = %q", got)
	}

	if got := costText(palette, &Cost{}); !strings.Contains(got, "by plan") ||
		!strings.Contains(got, "\x1b[38;2;136;136;136m") {
		t.Errorf("costText unpriced = %q", got)
	}
}
