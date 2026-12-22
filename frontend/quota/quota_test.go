package quota

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

const (
	testText   = "#404040"
	testMuted  = "#505050"
	testSubtle = "#606060"
)

func TestTitle_ProviderNames(t *testing.T) {
	for id, want := range map[string]string{
		"openai-codex": "OpenAI Codex",
		"openrouter":   "OpenRouter",
		"kimi-coding":  "Kimi Code",
		"ollama-cloud": "Ollama Cloud",
		"opencode-go":  "OpenCode Go",
		"zai":          "Z.ai",
		"some-new-api": "Some New Api",
	} {
		if got := Title(id); got != want {
			t.Errorf("Title(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestView_PlanUsageBarsUseThresholdTokens(t *testing.T) {
	palette := style.Palette{
		style.Accent: "#101010", style.Warning: "#202020", style.Error: "#303030",
		style.Text: testText, style.TextMuted: testMuted, style.TextSubtle: testSubtle,
	}
	v := View{Data: Data{
		Provider: "openai-codex",
		Windows:  []Window{{Label: "5h", Used: 10}, {Label: "Weekly", Used: 85}},
	}}

	rows := v.windowRows(palette, v.Data.Windows, 60, 6, 0, true)
	for row, want := range []string{"16;16;16", "32;32;32"} {
		if !strings.Contains(rows[row].text, want) {
			t.Errorf("window %d lacks threshold colour %s: %q", row, want, rows[row].text)
		}
	}

	v.Data.Windows[1].Used = 96

	rows = v.windowRows(palette, v.Data.Windows, 60, 6, 0, true)
	if !strings.Contains(rows[1].text, "48;48;48") {
		t.Errorf("96%% window lacks error colour: %q", rows[1].text)
	}

	if !strings.Contains(rows[1].text, style.BarFill) || !strings.Contains(rows[1].text, style.BarTrack) {
		t.Errorf("window lacks progress bar glyphs: %q", rows[1].text)
	}
}

func TestView_HistoryBarsUseSparklineAndMutedLabel(t *testing.T) {
	palette := style.Palette{
		style.Accent: "#101010", style.Text: testText, style.TextMuted: testMuted, style.TextSubtle: testSubtle,
	}
	v := View{Data: Data{History: []Series{{Label: "tokens", Points: []Point{{Value: 1}, {Value: 4}, {Value: 9}}}}}}

	rows := v.historyRows(palette, 60)
	if len(rows) != 1 || !strings.Contains(rows[0].text, "80;80;80") || !strings.Contains(rows[0].text, "16;16;16") {
		t.Fatalf("history row = %q", rows[0].text)
	}

	if !strings.Contains(ansi.Strip(rows[0].text), "▁▄█") {
		t.Fatalf("history row lacks sparkline bars: %q", ansi.Strip(rows[0].text))
	}
}

func TestView_DetailPageUsesKeyValue(t *testing.T) {
	palette := style.Palette{style.Text: testText, style.TextMuted: testMuted, style.TextSubtle: testSubtle}
	now := time.Unix(1_800_000_000, 0)
	v := View{Now: now}
	v.focus = entry{kind: kindWindow, index: 0}
	v.Data.Windows = []Window{{Label: "Weekly", Used: 91, ResetsAt: now.Unix() + 3600}}

	lines := v.detailLines(palette, 60)
	if plain := ansi.Strip(strings.Join(lines, "\n")); !strings.Contains(plain, "Window") ||
		!strings.Contains(plain, "Weekly") {
		t.Fatalf("detail = %q", plain)
	}

	if !strings.Contains(lines[0], "\x1b[38;2;80;80;80m") || !strings.Contains(lines[0], "\x1b[38;2;64;64;64m") {
		t.Fatalf("detail key/value colours missing: %q", lines[0])
	}
}
