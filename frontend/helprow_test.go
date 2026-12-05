package frontend

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestFitInfo(t *testing.T) {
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
			model, thinking := fitInfo(tt.model, tt.thinking, tt.width)
			if model != tt.wantModel || thinking != tt.wantThinking {
				t.Errorf("fitInfo = (%q, %q), want (%q, %q)", model, thinking, tt.wantModel, tt.wantThinking)
			}
		})
	}
}

func TestInfoLabels(t *testing.T) {
	if got := modelLabel("moonshotai/kimi-k2.7-code:floor"); got != "kimi-k2.7-code:floor" {
		t.Errorf("modelLabel = %q", got)
	}

	for level, want := range map[string]string{"": "", "off": "thinking off", "medium": "medium"} {
		if got := thinkingLabel(level); got != want {
			t.Errorf("thinkingLabel(%q) = %q, want %q", level, got, want)
		}
	}
}

func TestFitInfoWideRunes(t *testing.T) {
	for width := 1; width <= 30; width++ {
		model, thinking := fitInfo("模型名称很长的模型-k2", "medium", width) //nolint:gosmopolitan // wide runes are the point

		total := ansi.StringWidth(model)
		if thinking != "" {
			total += ansi.StringWidth(infoSep + thinking)
		}

		if total > width {
			t.Errorf("width %d: %q + %q is %d cells", width, model, thinking, total)
		}
	}
}
