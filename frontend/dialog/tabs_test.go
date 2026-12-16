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
	}, area(70, 20))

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
		}, area(size[0], size[1]))

		joined := ansi.Strip(strings.Join(block.Lines, "\n"))
		if len(block.Lines) > size[1] || !strings.Contains(joined, "Type to filter") ||
			!strings.Contains(joined, "Example") || !strings.Contains(joined, "esc close") {
			t.Errorf("%v: %d lines\n%s", size, len(block.Lines), joined)
		}
	}
}

func TestSettingsBoxKeepsOneHeightAndTopAcrossTabs(t *testing.T) {
	area := area(140, 40)

	rows := make([]Row, 30)
	for i := range rows {
		rows[i] = Row{Title: "Setting", Info: "on"}
	}

	note := strings.Repeat("Saved to a long path. ", 12)

	cases := []Tabs{
		{
			Title: "Settings", Names: []string{"One"}, Filter: &Input{}, Rows: []Row{{Title: "Only row"}},
			Hints: []Hint{HintClose},
		},
		{Title: "Settings", Names: []string{"One"}, Filter: &Input{}, Rows: rows, Hints: []Hint{HintClose}},
		{
			Title: "Settings", Names: []string{"One"}, Filter: &Input{}, Rows: []Row{{Title: "Only row"}}, Note: note,
			Hints: []Hint{HintClose},
		},
	}

	var first Block

	for i, tt := range cases {
		var m Modal

		block := m.Tabs(style.Palette{}, "settings", tt, area)
		if i == 0 {
			first = block

			if len(block.Lines) != 38 {
				t.Errorf("height = %d, want the full 38 rows at 140x40", len(block.Lines))
			}

			continue
		}

		if len(block.Lines) != len(first.Lines) || block.Y != first.Y {
			t.Errorf("case %d: %d rows at y %d, want %d rows at y %d", i, len(block.Lines), block.Y,
				len(first.Lines), first.Y)
		}
	}
}

func TestLongSettingsHelpWrapsWithoutEllipsis(t *testing.T) {
	const help = "Check each tool call against the rules. Saved to /tmp/pig-crush/agent/pig-crush/permissions.json. " +
		"Rules go in its \"permission\" map, in pigpen's format: a tool, or a tool with wildcard patterns over its " +
		"command or path, set to allow, ask or deny; the last matching rule wins. A convenience, not a sandbox: " +
		"docs/ref/permissions.md lists what a rule cannot catch."

	var m Modal

	block := m.Tabs(style.Palette{}, "settings", Tabs{
		Title: "Settings", Names: []string{"Permissions"}, Filter: &Input{}, Note: help,
		Rows: []Row{{Title: "Permission rules", Info: "off"}}, Selected: 0, Hints: []Hint{HintClose},
	}, area(140, 40))

	plain := ansi.Strip(strings.Join(block.Lines, "\n"))
	full := strings.Join(strings.Fields(strings.ReplaceAll(plain, "│", "")), "")
	compact := strings.Join(strings.Fields(help), "")

	if !strings.Contains(full, compact) {
		t.Errorf("the full help text is missing:\n%s", plain)
	}

	if strings.Contains(plain, "…") {
		t.Errorf("the help text ends in an ellipsis:\n%s", plain)
	}
}
