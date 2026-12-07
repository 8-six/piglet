package crush

import (
	"math"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush/internal/stats"
)

func TestBreakdown(t *testing.T) {
	r := report{
		Used: 1000, Window: 4000, Known: true,
		Prompt: prompt{
			text:   strings.Repeat("x", 400), // 100 tokens, of which 20 are skills and 10 memory
			skills: []skillRef{{Name: "a"}}, skillTokens: 20, memory: 10,
			tools: []tool{
				{Name: "read", Tokens: 50, Active: true},
				{Name: "mcp__srv__t", Tokens: 30, Active: true, MCP: true},
				{Name: "off", Tokens: 999},
			},
		},
	}

	got := map[string]int{}
	for _, p := range r.breakdown() {
		got[p.Label] = p.Tokens
	}

	want := map[string]int{
		"Messages": 1000 - 70 - 50 - 30 - 20 - 10, "System tools": 50, "System prompt": 70, "Skills": 20,
		"MCP server tools": 30, "Memory files": 10, "Free space": 3000,
	}

	for label, tokens := range want {
		if got[label] != tokens {
			t.Errorf("%s = %d, want %d", label, got[label], tokens)
		}
	}
}

func TestBreakdownWithoutPiGsCountSumsTheEstimates(t *testing.T) {
	r := report{Window: 1000, Prompt: prompt{text: strings.Repeat("x", 400), tools: []tool{{Tokens: 50, Active: true}}}}

	got := map[string]int{}
	for _, p := range r.breakdown() {
		got[p.Label] = p.Tokens
	}

	if got["Messages"] != 0 || got["System prompt"] != 100 || got["Free space"] != 850 {
		t.Errorf("breakdown = %v, want no messages, 100 prompt tokens and 850 free", got)
	}
}

func TestCostAndPriced(t *testing.T) {
	r := report{
		Totals: stats.Totals{Input: 1_000_000, Output: 500_000, CacheRead: 2_000_000, CacheWrite: 1_000_000},
		Rates:  rates{Input: 3, Output: 15, CacheRead: 0.3, CacheWrite: 3.75},
	}

	if got, want := r.cost(), 3+7.5+0.6+3.75; math.Abs(got-want) > 1e-9 {
		t.Errorf("cost = %v, want %v", got, want)
	}

	if !r.priced() || (report{}).priced() {
		t.Error("priced must be true only with a rate")
	}
}
