package checkpoints

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestListShowsTimeFilesAndSizeNewestFirst(t *testing.T) {
	text := plain(opened(sample()).Render(style.Palette{}, area(120, 40), -1))

	for _, want := range []string{
		"Checkpoints", "2 checkpoints · 2.2 KiB · 1 undone", "#3", "3m ago", "fix the parser", "2 files", "1.5 KiB",
		"#1", "2h ago", "1 file", "800 B", "Undone", "#2", "undone prompt", "enter files", "s restore", "u undo",
		"r redo", "esc close",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q\n%s", want, text)
		}
	}

	if strings.Index(text, "#3") > strings.Index(text, "#1") || strings.Index(text, "#1") > strings.Index(text, "#2") {
		t.Errorf("newest first, undone last\n%s", text)
	}
}

func TestFrameRowsMatchMouseTargets(t *testing.T) {
	palette := style.Palette{style.FgBase: "#ffffff", style.Primary: "#ff0000"}
	labels := []string{"#3", "#1", "#2"}
	v := opened(sample())

	block := v.Render(palette, area(120, 40), -1)
	if block.List == nil {
		t.Fatal("missing mouse targets")
	}

	for index, label := range labels {
		row := slices.Index(block.List.Rows, strconv.Itoa(index))
		if row < 0 {
			t.Fatalf("missing target for %q", label)
		}

		screenRow := block.List.Top + row
		if !strings.Contains(ansi.Strip(block.Lines[screenRow]), label) {
			t.Errorf("target %d points to %q, want %q", index, ansi.Strip(block.Lines[screenRow]), label)
		}

		hovered := v.Render(palette, area(120, 40), index)
		if index != 0 && hovered.Lines[screenRow] == block.Lines[screenRow] {
			t.Errorf("hover did not highlight %q", label)
		}

		clicked := opened(sample())
		clicked.Click(index)

		if !clicked.Detailed() || clicked.Cursor != index {
			t.Errorf("click %q: detailed %v, cursor %d", label, clicked.Detailed(), clicked.Cursor)
		}
	}
}

func TestHeightFollowsTheContent(t *testing.T) {
	short := opened(Data{Enabled: true, Checkpoints: sample().Checkpoints[:1]}).
		Render(style.Palette{}, area(120, 40), -1)

	if len(short.Lines) > 8 {
		t.Errorf("one checkpoint makes a short dialog, got %d rows", len(short.Lines))
	}

	many := sample()

	for i := range 60 {
		cp := Checkpoint{ID: 10 + i, Label: "p", Files: []File{{Path: "f"}}}
		many.Checkpoints = append(many.Checkpoints, cp)
	}

	tall := opened(many).Render(style.Palette{}, area(120, 24), -1)
	if len(tall.Lines) > 24 {
		t.Errorf("never taller than the window, got %d", len(tall.Lines))
	}
}

func TestEmptyStates(t *testing.T) {
	tests := []struct {
		name string
		data Data
		want string
	}{
		{"on, nothing yet", Data{Enabled: true, Tools: []string{"edit"}}, "No checkpoints yet"},
		{"off", Data{}, "Checkpoints are off"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if text := plain(opened(tt.data).Render(style.Palette{}, area(120, 40), -1)); !strings.Contains(text, tt.want) {
				t.Errorf("want %q\n%s", tt.want, text)
			}
		})
	}
}

func TestNarrowOverlayDropsColumnsBeforeTheLabel(t *testing.T) {
	text := plain(opened(sample()).Render(style.Palette{}, area(50, 40), -1))

	if !strings.Contains(text, "fix the par") || !strings.Contains(text, "2 files") || strings.Contains(text, "1.5 KiB") {
		t.Errorf("the label stays, the size goes first\n%s", text)
	}
}

func TestOlderCheckpointsAreCountedNotListed(t *testing.T) {
	d := sample()
	d.Older = 4

	text := plain(opened(d).Render(style.Palette{}, area(120, 40), -1))
	if !strings.Contains(text, "And 4 older checkpoints not listed") {
		t.Errorf("missing the older line\n%s", text)
	}
}

func TestAgeTextSaysJustNowAndAgo(t *testing.T) {
	v := &View{Now: now()}
	at := func(d time.Duration) Checkpoint { return Checkpoint{Time: now().Add(-d).UnixMilli()} }

	if got := ageText(at(2*time.Second), v); got != "just now" {
		t.Errorf("recent = %q", got)
	}

	if got := ageText(at(5*time.Minute), v); got != "5m ago" {
		t.Errorf("minutes = %q", got)
	}

	if got := ageText(Checkpoint{}, v); got != "" {
		t.Errorf("unknown = %q", got)
	}
}

func TestSectionHeadersAppearOnlyWithBothKinds(t *testing.T) {
	both := plain(opened(sample()).Render(style.Palette{}, area(120, 40), -1))
	if !strings.Contains(both, "Checkpoints ─") || !strings.Contains(both, "Undone ─") {
		t.Errorf("both headers\n%s", both)
	}

	only := sample()
	only.Undone = nil

	if text := plain(opened(only).Render(style.Palette{}, area(120, 40), -1)); strings.Contains(text, "Undone") {
		t.Errorf("no undone, no header\n%s", text)
	}
}
