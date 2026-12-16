package checkpoints

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestDetailShowsPromptTimeAndFileCounts(t *testing.T) {
	v := opened(sample())
	v.Click(1)

	text := plain(v.Render(style.Palette{}, area(120, 40), -1))

	for _, want := range []string{"Prompt", "first prompt", "Time", "(2h ago)", "1 file · 800 B", "main.go", "deleted"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q\n%s", want, text)
		}
	}
}

func TestUndonePageSaysSo(t *testing.T) {
	v := opened(sample())
	v.Click(2)

	text := plain(v.Render(style.Palette{}, area(120, 40), -1))

	if !strings.Contains(text, "undone, r redoes the first undone one") {
		t.Errorf("undone page\n%s", text)
	}
}

func TestSkippedFilesAreListedWithTheirReason(t *testing.T) {
	d := sample()
	d.Checkpoints[0].Skipped = []Skipped{{Path: "big.bin", Reason: "too large"}}

	v := opened(d)
	v.Click(0)

	if text := plain(v.Render(style.Palette{}, area(120, 40), -1)); !strings.Contains(text, "big.bin — too large") {
		t.Errorf("skipped file\n%s", text)
	}
}

func TestPageLeavesWhenItsCheckpointDisappears(t *testing.T) {
	v := opened(sample())
	v.Click(0)
	v.Data.Checkpoints = v.Data.Checkpoints[1:]

	text := plain(v.Render(style.Palette{}, area(120, 40), -1))

	if v.Detailed() || !strings.Contains(text, "#1") {
		t.Errorf("the overlay falls back to the list: detailed %v\n%s", v.Detailed(), text)
	}
}

func TestChangeTokenColoursEachKind(t *testing.T) {
	seen := map[style.Token]string{}

	for _, change := range []string{"created", "modified", "deleted"} {
		token := changeToken(change)
		if other, dup := seen[token]; dup {
			t.Errorf("%s and %s share a colour", change, other)
		}

		seen[token] = change
	}

	if changeToken("unchanged") != style.FgMostSubtle {
		t.Error("unchanged is dim")
	}
}
