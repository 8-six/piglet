package dialog

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func TestTabStrip_WindowsAroundTheCurrentTab(t *testing.T) {
	names := []string{"alpha", "beta", "gamma", "delta", "epsilon"}

	got, spans := TabStrip(style.Palette{}, names, 2, map[int]bool{2: true}, false, 24, "")
	text := ansi.Strip(got)

	if ansi.StringWidth(got) > 24 || !strings.Contains(text, icon.Done.String()+" gamma") {
		t.Errorf("strip = %q", text)
	}

	if !strings.Contains(text, style.PreviousMarker) || !strings.Contains(text, style.FocusMarker) {
		t.Errorf("no markers: %q", text)
	}

	if spans[2][1] <= spans[2][0] || spans[0][1] <= spans[0][0] {
		t.Errorf("spans = %v", spans)
	}

	if empty, _ := TabStrip(style.Palette{}, nil, 0, nil, false, 24, ""); empty != "" {
		t.Errorf("empty = %q", empty)
	}
}

func TestDescriptionBox_ShowsTheWholeText(t *testing.T) {
	long := strings.Repeat("word ", 40) + "/a/very/long/path/that/does/not/fit/at/all " + strings.Repeat("y", 40)

	for _, text := range []string{"", "one\ntwo", long} {
		got := descriptionBox(style.Palette{}, text, 30, style.FgBase)
		if len(got) <= DescriptionLines || strings.Count(strings.Join(got, " "), "word") != strings.Count(text, "word") {
			t.Fatalf("%q =\n%s", text, strings.Join(got, "\n"))
		}

		for _, line := range got {
			if ansi.StringWidth(line) > 30 {
				t.Errorf("%q is wider than 30", line)
			}
		}
	}
}
