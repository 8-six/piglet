package quota

import (
	"slices"
	"testing"
	"time"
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

func TestData_SectionsFollowWhatIsThere(t *testing.T) {
	var none *Data
	if none.Usable() || none.Sections() != nil {
		t.Error("nil data is usable")
	}

	balance := &Data{Provider: "p", Credits: &Credits{}}
	if got := balance.Sections(); !slices.Equal(got, []string{SectionCredits}) {
		t.Errorf("a balance alone = %v", got)
	}

	d := &Data{Provider: "p", Windows: []Window{{}}}
	if got := d.Sections(); !slices.Equal(got, []string{SectionWindows}) {
		t.Errorf("bare = %v", got)
	}

	d.Credits, d.Models, d.History, d.Cache = &Credits{}, []ModelLimit{{}}, []Series{{}}, &Cache{}
	want := []string{SectionWindows, SectionCredits, SectionModels, SectionHistory, SectionAnalytics}

	if got := d.Sections(); !slices.Equal(got, want) {
		t.Errorf("full = %v", got)
	}
}

func TestWindow_PercentIsClampedAndResetsCountDown(t *testing.T) {
	if (Window{Used: 140}).Percent() != 100 || (Window{Used: -1}).Percent() != 0 || (Window{Used: 9.5}).Percent() != 10 {
		t.Error("percent is not clamped")
	}

	now := time.Unix(1000, 0)
	if _, ok := (Window{}).Left(now); ok {
		t.Error("a window without a reset has time left")
	}

	if left, ok := (Window{ResetsAt: 10}).Left(now); !ok || left != 0 {
		t.Errorf("past reset = %v", left)
	}
}

func TestDurations_ShortCountdownElapsed(t *testing.T) {
	for d, want := range map[time.Duration][2]string{
		time.Second:      {"", "now"},
		2 * time.Minute:  {"2m", "2m"},
		25 * time.Hour:   {"25h", "1d 1h"},
		3 * day:          {"3d", "3d 0h"},
		90 * time.Minute: {"1h", "1h 30m"},
	} {
		if Short(d) != want[0] || Countdown(d) != want[1] {
			t.Errorf("%v = %q, %q", d, Short(d), Countdown(d))
		}
	}

	now := time.Unix(1000, 0)
	if Elapsed(0, now) != "" || Elapsed(990, now) != "just now" || Elapsed(400, now) != "10m ago" {
		t.Error("elapsed is wrong")
	}
}
