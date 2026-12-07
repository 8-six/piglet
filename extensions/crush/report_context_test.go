package crush

import (
	"strings"
	"testing"
	"time"
)

func TestContextRows(t *testing.T) {
	r := report{
		Model: "m", Provider: "p", Thinking: "high", Used: 10, Window: 100, Known: true, Now: time.Unix(0, 0),
		Prompt: prompt{
			tools:  []tool{{Name: "read", Tokens: 5, Active: true}, {Name: "mcp__fs__ls", Tokens: 7, Active: true, MCP: true}},
			skills: []skillRef{{Name: "a"}, {Name: "b"}},
		},
		Quota: &quotaEntry{Windows: []quotaWindow{{Label: "5h", Used: 3, ResetsAt: 4 * 3600}}},
	}

	ctx := strings.Join(contextRows(nil, r, 50), "\n")
	for _, want := range []string{
		"◇ p/m · thinking high", "10 of 100 (10%)", "5h", "3% · 4h", "2 active, 12 tokens", "1 server, 1 tool",
		"Skills", "by plan",
	} {
		if !strings.Contains(ctx, want) {
			t.Errorf("context screen lacks %q:\n%s", want, ctx)
		}
	}

	if strings.Contains(strings.Join(contextRows(nil, report{}, 50), "\n"), "Plan usage") {
		t.Error("plan usage shown without data")
	}

	if strings.Contains(strings.Join(contextRows(nil, report{Thinking: "off"}, 50), "\n"), "thinking") {
		t.Error("thinking shown while it is off")
	}
}

func TestQuotaRowsShowEachWindowWithItsReset(t *testing.T) {
	r := report{
		Now: time.Unix(0, 0),
		Quota: &quotaEntry{Windows: []quotaWindow{
			{Label: "5h", Used: 41.6, ResetsAt: 2 * 3600}, {Label: "week", Used: 7},
		}},
	}

	rows := quotaRows(nil, r, 30)
	text := strings.Join(rows, "\n")

	if !strings.Contains(text, "Plan usage") || !strings.Contains(text, "42% · 2h") || !strings.Contains(text, "week") ||
		strings.Contains(rows[len(rows)-1], "·") {
		t.Errorf("quota rows:\n%s", text)
	}

	if quotaRows(nil, report{}, 30) != nil {
		t.Error("rows without a quota")
	}
}
