package frontend

import (
	"testing"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/quota"
	"github.com/8-six/pig-crush/frontend/style"
)

func TestFit(t *testing.T) {
	tests := []struct {
		name            string
		model, thinking string
		width           int
		wantModel       string
		wantThinking    string
	}{
		{"fits", "kimi-k2.7-code", "medium", 40, "kimi-k2.7-code", "medium"},
		{"model cut first", "kimi-k2.7-code", "medium", 20, "kimi-k2.7-…", "medium"},
		{"thinking dropped last", "kimi-k2.7-code", "medium", 12, "kimi-k2.7-c…", ""},
		{"no model, nothing", "", "medium", 40, "", ""},
		{"no thinking", "kimi", "", 40, "kimi", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model, thinking := helpFit(tt.model, tt.thinking, tt.width)
			if model != tt.wantModel || thinking != tt.wantThinking {
				t.Errorf("Fit = (%q, %q), want (%q, %q)", model, thinking, tt.wantModel, tt.wantThinking)
			}
		})
	}
}

func TestFitWideRunes(t *testing.T) {
	for width := 1; width <= 30; width++ {
		model, thinking := helpFit("模型名称很长的模型-k2", "medium", width) //nolint:gosmopolitan // wide runes are the point

		total := ansi.StringWidth(model)
		if thinking != "" {
			total += ansi.StringWidth(helpInfoSep + thinking)
		}

		if total > width {
			t.Errorf("width %d: %q + %q is %d cells", width, model, thinking, total)
		}
	}
}

func TestLabels(t *testing.T) {
	if got := helpModelLabel("moonshotai/kimi-k2.7-code:floor"); got != "kimi-k2.7-code:floor" {
		t.Errorf("ModelLabel = %q", got)
	}

	for level, want := range map[string]string{"": "", "off": "Thinking Off", "medium": "Medium"} {
		if got := helpThinkingLabel(level); got != want {
			t.Errorf("ThinkingLabel(%q) = %q, want %q", level, got, want)
		}
	}
}

func TestContextChip(t *testing.T) {
	tests := []struct {
		name  string
		usage fe.ContextUsage
		want  string
	}{
		{"known", fe.ContextUsage{Tokens: 45_000, ContextWindow: 200_000}, "ctx 45k/200k"},
		{"unknown after compaction", fe.ContextUsage{Unknown: true, ContextWindow: 200_000}, ""},
		{"no window", fe.ContextUsage{Tokens: 10}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := helpContextChip(tt.usage); got != tt.want {
				t.Errorf("ContextChip = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestQuotaChip(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	q := &quota.Data{Provider: "p", Windows: []quota.Window{
		{Label: "5h", Used: 31, ResetsAt: now.Add(2*time.Hour + 10*time.Minute).Unix()},
		{Label: "Weekly", Used: 5, ResetsAt: now.Add(3 * 24 * time.Hour).Unix()},
		{Label: "Daily", Used: 50},
		{Label: "Soon", Used: 1, ResetsAt: now.Add(20 * time.Second).Unix()},
	}}

	tests := []struct {
		name string
		now  time.Time
		want string
	}{
		{"with resets", now, "5h 31% ↻2h ● Weekly 5% ↻3d ● Daily 50% ● Soon 1% ↻now"},
		{"without resets", time.Time{}, "5h 31% ● Weekly 5% ● Daily 50% ● Soon 1%"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := helpQuotaChip(q, tt.now); got != tt.want {
				t.Errorf("QuotaChip = %q, want %q", got, tt.want)
			}
		})
	}

	if got := helpQuotaChip(&quota.Data{}, now); got != "" {
		t.Errorf("empty data chip = %q", got)
	}
}

func TestNearest(t *testing.T) {
	q := &quota.Data{Windows: []quota.Window{{Used: 10}, {Used: 93}, {Used: 40}}}
	if got := helpNearest(q); got != 1 {
		t.Errorf("Nearest = %d, want 1", got)
	}
}

func TestWarnToken(t *testing.T) {
	for used, want := range map[float64]style.Token{
		10: style.FgMostSubtle, 70: style.Warning, 89.9: style.Warning, 90: style.Error, 100: style.Error,
	} {
		if got := helpWarnToken(used, 70, 90); got != want {
			t.Errorf("WarnToken(%v) = %v, want %v", used, got, want)
		}
	}
}
