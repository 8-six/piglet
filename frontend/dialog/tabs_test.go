package dialog

import (
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

//nolint:gocognit // each visible span is checked against the painted strip
func TestTabWindowSpans(t *testing.T) {
	names := []string{
		"General", "Display", "Images", "Crush", "Pruning", "Checkpoints", "Agents",
		"Extraordinarily long \u8a2d\u5b9a label",
	}

	for _, width := range []int{20, 68, 98} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			line, spans := tabStripWindow(style.Palette{}, names, 4, false, width, "")
			if ansi.StringWidth(line) > width {
				t.Fatalf("width = %d", ansi.StringWidth(line))
			}

			for i, span := range spans {
				if span[0] == span[1] {
					continue
				}

				if span[0] < 0 || span[1] > ansi.StringWidth(line) {
					t.Errorf("span %d = %v", i, span)
				}

				if strings.TrimSpace(ansi.Strip(ansi.Cut(line, span[0], span[1]))) == "" {
					t.Errorf("empty span %d", i)
				}
			}
		})
	}
}

func TestSettingsHelpBelowRows(t *testing.T) {
	var m Modal

	block := m.Tabs(style.Palette{}, "settings", Tabs{
		Title: "Settings", Names: []string{"Crush"}, Rows: []Row{{Title: "Example", Modified: true}},
		Selected: 0, Note: "Helpful", Hints: []Hint{HintClose},
	}, 70, 20)

	joined := ansi.Strip(strings.Join(block.Lines, "\n"))
	if !strings.Contains(joined, "Example *") || strings.Index(joined, "Helpful") < strings.Index(joined, "Example") {
		t.Errorf("rows = %s", joined)
	}

	if len(block.Lines) > 18 {
		t.Errorf("height = %d", len(block.Lines))
	}
}

func TestSettingsFitsShortTerminals(t *testing.T) {
	for _, size := range [][2]int{{60, 12}, {40, 10}} {
		var m Modal

		block := m.Tabs(style.Palette{}, "settings", Tabs{
			Title: "Settings", Names: []string{"Crush"}, Filter: &Input{},
			Rows: []Row{{Title: "Example"}}, Selected: 0, Note: "Helpful", Hints: []Hint{HintClose},
		}, size[0], size[1])

		joined := ansi.Strip(strings.Join(block.Lines, "\n"))
		if len(block.Lines) > size[1] || !strings.Contains(joined, "Type to filter") ||
			!strings.Contains(joined, "Example") || !strings.Contains(joined, "esc close") {
			t.Errorf("%v: %d lines\n%s", size, len(block.Lines), joined)
		}
	}
}
