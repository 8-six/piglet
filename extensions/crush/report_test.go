package crush

import (
	"strings"
	"testing"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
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

func TestCostRows(t *testing.T) {
	r := report{Totals: totals{Input: 2_000_000, Messages: 3}, Rates: rates{Input: 3}}

	text := strings.Join(costRows(nil, r, 60), "\n")
	for _, want := range []string{"2.0M × $3.00/M = $6.00", "$6.00", "3 assistant messages"} {
		if !strings.Contains(text, want) {
			t.Errorf("cost screen lacks %q:\n%s", want, text)
		}
	}

	free := strings.Join(costRows(nil, report{}, 60), "\n")
	if !strings.Contains(free, "by plan") {
		t.Errorf("unpriced model should read by plan:\n%s", free)
	}
}

func TestToolAndContextRows(t *testing.T) {
	r := report{
		Model: "m", Provider: "p", Used: 10, Window: 100, Known: true, Now: time.Unix(0, 0),
		Calls: map[string]int{"read": 2},
		Prompt: prompt{tools: []tool{
			{Name: "read", Source: "builtin", Tokens: 5, Active: true},
			{Name: "mcp__fs__ls", Source: "mcp", Tokens: 7, Active: true, MCP: true},
		}},
		Usage: &planUsage{Limits: []planLimit{{Label: "5h", Utilization: 3, ResetsAt: 4 * 3600}}},
	}

	tools := strings.Join(toolRows(nil, r, 50), "\n")
	if !strings.Contains(tools, "2 calls  5") || !strings.Contains(tools, "mcp ─") {
		t.Errorf("tools screen:\n%s", tools)
	}

	ctx := strings.Join(contextRows(nil, r, 50), "\n")
	for _, want := range []string{"◇ p/m", "10 of 100 (10%)", "5h", "3% · 4h", "1 server, 1 tool"} {
		if !strings.Contains(ctx, want) {
			t.Errorf("context screen lacks %q:\n%s", want, ctx)
		}
	}

	if strings.Contains(strings.Join(contextRows(nil, report{}, 50), "\n"), "Plan usage") {
		t.Error("plan usage shown without data")
	}
}

func TestWrap(t *testing.T) {
	tests := []struct {
		line  string
		width int
		want  string
	}{
		{"aa bb cc", 5, "aa bb|cc"},
		{"abcdefgh", 3, "abc|def|gh"},
		{"", 5, ""},
	}

	for _, tt := range tests {
		if got := strings.Join(wrap(tt.line, tt.width), "|"); got != tt.want {
			t.Errorf("wrap(%q, %d) = %q, want %q", tt.line, tt.width, got, tt.want)
		}
	}
}

func TestSessionChoices(t *testing.T) {
	now := time.Unix(100000, 0)
	name := "named"

	infos := []sdk.SessionInfo{
		{Path: "/old", FirstMessage: "hello\nworld", Modified: now.Add(-3 * time.Hour)},
		{Path: "/cur", Name: &name, Modified: now.Add(-time.Minute)},
		{Path: "/dup", FirstMessage: "hello", Modified: now.Add(-3 * time.Hour)},
	}

	labels, paths := sessionChoices(infos, "/cur", now)
	want := []string{"● named  1m", "  hello  3h", "  hello  3h (2)"}

	if strings.Join(labels, "|") != strings.Join(want, "|") {
		t.Fatalf("labels = %q, want %q", labels, want)
	}

	if paths[labels[0]] != "/cur" || paths[labels[2]] != "/dup" {
		t.Errorf("paths = %v", paths)
	}
}
