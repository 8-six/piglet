package crushask

import (
	"strconv"
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk/tui"
)

func TestDialogFitsWidths(t *testing.T) {
	for _, width := range []int{33, 53, 153, 193} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			questions := sample(false, false, false, false)
			for i := range questions {
				questions[i].Header = "A long header"
				questions[i].Question = strings.Repeat("question ", 12)
				questions[i].Options[0] = option{
					Label: strings.Repeat("label ", 8), Description: strings.Repeat("description ", 8),
					Preview: strings.Repeat("preview ", 8),
				}
			}

			m := newModel(questions)
			rows := m.view(nil, width)

			for _, row := range rows {
				if got := tui.VisibleWidth(row); got > width {
					t.Errorf("row width = %d, want at most %d: %q", got, width, row)
				}
			}

			if !strings.Contains(strings.Join(rows, "\n"), "Submit") {
				t.Error("submit tab is missing")
			}
		})
	}
}

func TestViewRows(t *testing.T) {
	qs := sample(false, true)
	qs[0].Options[0].Description = "the first"
	qs[0].Options[1].Preview = "line one\nline two"
	m := newModel(qs)

	text := strings.Join(m.view(nil, 40), "\n")
	for _, want := range []string{"Questions ╱", "○ H", "Submit", "▸ ○ A", "the first", "Type something…"} {
		if !strings.Contains(text, want) {
			t.Errorf("view lacks %q:\n%s", want, text)
		}
	}

	press(m, keyDown)

	text = strings.Join(m.view(nil, 40), "\n")
	if !strings.Contains(text, "Preview") || !strings.Contains(text, "line two") {
		t.Errorf("focusing an option with a preview should show it:\n%s", text)
	}

	press(m, keyRight, keyRight)

	if text = strings.Join(m.view(nil, 40), "\n"); !strings.Contains(text, "not answered") {
		t.Errorf("review should flag unanswered questions:\n%s", text)
	}

	for _, row := range m.view(nil, 40) {
		if n := len([]rune(row)); n > 40 {
			t.Errorf("row %q is %d wide, want at most 40", row, n)
		}
	}
}
