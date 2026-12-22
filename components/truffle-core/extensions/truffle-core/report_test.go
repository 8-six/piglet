package trufflecore

import (
	"testing"

	"github.com/8-six/truffle/extensions/truffle-core/internal/stats"
)

func TestReport_CostAddsExtensionUsage(t *testing.T) {
	t.Parallel()

	r := report{
		Totals: stats.Totals{Input: 1_000_000, Output: 500_000}, Rates: rates{Input: 2, Output: 4},
		Extra: []stats.Extra{{Cost: 1}},
	}
	if r.cost() != 5 || !r.priced() || (report{}).priced() {
		t.Errorf("cost = %v", r.cost())
	}
}

func TestReport_BreakdownFillsTheWindow(t *testing.T) {
	t.Parallel()

	total := 0

	r := report{Window: 100, Used: 40, Known: true, Prompt: prompt{tools: []tool{{Active: true, Tokens: 10}}}}
	for _, p := range r.breakdown() {
		total += p.Tokens
	}

	if total != r.Window {
		t.Errorf("total = %d", total)
	}
}
