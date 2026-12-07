package crush

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush/internal/stats"
)

func TestCostRows(t *testing.T) {
	r := report{Totals: stats.Totals{Input: 2_000_000, Messages: 3}, Rates: rates{Input: 3}}

	text := strings.Join(costRows(nil, r, 60), "\n")
	for _, want := range []string{"2.0M × $3.00/M = $6.00", "$6.00", "3 assistant messages"} {
		if !strings.Contains(text, want) {
			t.Errorf("cost screen lacks %q:\n%s", want, text)
		}
	}

	free := strings.Join(costRows(nil, report{}, 60), "\n")
	if !strings.Contains(free, "by plan") || !strings.Contains(free, "billed by plan") {
		t.Errorf("unpriced model should read by plan:\n%s", free)
	}
}

func TestCostTextPaintsWithTheAccent(t *testing.T) {
	mark := func(token, text string) string { return "<" + token + ">" + text }

	priced := report{Totals: stats.Totals{Output: 1_000_000}, Rates: rates{Output: 2}}
	if got := costText(mark, priced); got != "<accent>$2.00" {
		t.Errorf("costText = %q", got)
	}

	if got := costText(mark, report{}); got != "<muted>by plan" {
		t.Errorf("costText unpriced = %q", got)
	}
}
