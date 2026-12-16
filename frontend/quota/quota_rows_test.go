package quota

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestQuotaRendersEachSectionThatHasData(t *testing.T) {
	full := plain(viewOf(sample()).Render(style.Palette{}, area(50), -1))

	for _, want := range []string{
		"Quota", "Openai Codex", "Plus", "Plan usage", "5h", "23%", "resets in 4h 17m", "Weekly", "91%",
		"Credits and spend", "12.5", "40 USD of 100 USD per month", "Models", "gpt-6-astra", "available",
		"History", "tokens", "Analytics", "read 1.5k", "Messages", "Read 5m ago", "esc close",
	} {
		if !strings.Contains(full, want) {
			t.Errorf("missing %q\n%s", want, full)
		}
	}

	bare := sample()
	bare.Credits, bare.Spend, bare.Models, bare.History, bare.Cache, bare.Analytics = nil, nil, nil, nil, nil, nil
	text := plain(viewOf(bare).Render(style.Palette{}, area(50), -1))

	for _, not := range []string{"Credits", "Models", "History", "Analytics"} {
		if strings.Contains(text, not) {
			t.Errorf("%q shows without data\n%s", not, text)
		}
	}
}

func TestQuotaHidesSectionsTheSettingsTurnOff(t *testing.T) {
	v := viewOf(sample())
	v.Hide = map[string]bool{SectionModels: true, SectionWindows: true}

	text := plain(v.Render(style.Palette{}, area(50), -1))

	if strings.Contains(text, "gpt-6-astra") || !strings.Contains(text, "Plan usage") {
		t.Errorf("hide not applied; windows must always show\n%s", text)
	}
}
