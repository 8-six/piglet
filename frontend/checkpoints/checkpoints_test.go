package checkpoints

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func fixture() Data {
	return Data{
		Enabled: true, Tools: []string{"edit", "write"},
		Checkpoints: []Checkpoint{{
			ID: 1, Label: "fix the parser", Time: 1_700_000_000_000, Size: 12,
			Files: []File{
				{Path: "a.txt", Change: "modified", Size: 8},
				{Path: "b.txt", Change: "created", Size: 4},
			},
		}},
	}
}

func renderText(t *testing.T, v *View, width, height int) string {
	t.Helper()

	blk := v.Render(style.Palette{}, dialog.Area{X: 0, W: width, Rows: height}, -1)

	for _, line := range blk.Lines {
		if w := ansi.StringWidth(ansi.Strip(line)); w > width {
			t.Errorf("line wider than %d: %d %q", width, w, ansi.Strip(line))
		}
	}

	if len(blk.Lines) > height {
		t.Errorf("block taller than %d: %d", height, len(blk.Lines))
	}

	lines := make([]string, 0, len(blk.Lines))
	for _, line := range blk.Lines {
		lines = append(lines, ansi.Strip(line))
	}

	return strings.Join(lines, "\n")
}

func assertContains(t *testing.T, got string, wants ...string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing\n%s", want, got)
		}
	}
}

func assertNotContains(t *testing.T, got string, unwanted ...string) {
	t.Helper()

	for _, text := range unwanted {
		if strings.Contains(got, text) {
			t.Errorf("%q unexpectedly present\n%s", text, got)
		}
	}
}

func TestRenderDetailAtBothSizes(t *testing.T) {
	for _, size := range []struct{ w, h int }{{140, 40}, {119, 30}} {
		v := &View{Data: fixture()}
		v.Open()

		got := renderText(t, v, size.w, size.h)
		assertContains(t, got, "Checkpoints", "fix the parser", "2 files")

		act, taken := v.Key("\r")
		if act != None || !taken || !v.Detailed() {
			t.Fatalf("enter did not open the file list: act=%v taken=%v detailed=%v", act, taken, v.Detailed())
		}

		got = renderText(t, v, size.w, size.h)
		assertContains(t, got, "modified", "created", "a.txt", "b.txt")
		assertNotContains(t, got, "bash", "tool")
	}
}

func TestRenderDiffTitleAndEmptyState(t *testing.T) {
	v := &View{Data: fixture()}
	v.Open()

	v.Key("\r")
	v.ShowDiff("a.txt", []string{"@@ -1 +1 @@", "-old", "+new"})

	got := renderText(t, v, 140, 40)
	assertContains(t, got, "a.txt", "-old", "+new")
	assertNotContains(t, got, "bash")

	empty := &View{Data: Data{Enabled: true, Tools: []string{"edit", "write"}}}
	empty.Open()

	got = renderText(t, empty, 119, 30)
	assertContains(t, got, "Each file the agent edits or writes is kept here")
	assertNotContains(t, got, "bash")
}

func TestReadDiffUsesDisplayRows(t *testing.T) {
	dir := t.TempDir()
	before := filepath.Join(dir, "before")
	after := filepath.Join(dir, "after")

	err := os.WriteFile(before, []byte("same line\nold line\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(after, []byte("same line\nnew line\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	rows, err := ReadDiff(File{Path: "note.txt", Before: before, After: after})
	if err != nil {
		t.Fatal(err)
	}

	got := strings.Join(rows, "\n")
	for _, want := range []string{" 1 same line", "-2 old line", "+2 new line"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing\n%s", want, got)
		}
	}

	for _, unwanted := range []string{"---", "+++", "@@"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("raw unified diff marker %q kept\n%s", unwanted, got)
		}
	}
}

func TestChangeTypeTokens(t *testing.T) {
	for change, want := range map[string]style.Token{
		"modified": style.Warning,
		"created":  style.Success,
		"deleted":  style.Error,
	} {
		if got := changeToken(change); got != want {
			t.Errorf("changeToken(%q) = %q, want %q", change, got, want)
		}
	}
}
