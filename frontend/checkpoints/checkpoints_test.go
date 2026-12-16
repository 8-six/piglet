package checkpoints

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

const bashTool = "bash"

func fixture() Data {
	return Data{
		Enabled: true, Tools: []string{"edit", "write"},
		Checkpoints: []Checkpoint{{
			ID: 1, Label: "bash prompt", Time: 1_700_000_000_000, Size: 12,
			Files: []File{
				{Path: "a.txt", Change: "modified", Size: 8, Tool: bashTool},
				{Path: "b.txt", Change: "created", Size: 4},
			},
			Skipped: []Skipped{
				{Path: "bin.dat", Reason: "binary file", Tool: bashTool},
				{Path: bashTool, Reason: "baseline limit exceeded", Tool: bashTool},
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

func TestRenderDetailMarksBashAndNoticesAtBothSizes(t *testing.T) {
	for _, size := range []struct{ w, h int }{{140, 40}, {119, 30}} {
		v := &View{Data: fixture()}
		v.Open()

		got := renderText(t, v, size.w, size.h)
		assertContains(t, got, "Checkpoints", "bash prompt", "2 files")

		act, taken := v.Key("\r")
		if act != None || !taken || !v.Detailed() {
			t.Fatalf("enter did not open the file list: act=%v taken=%v detailed=%v", act, taken, v.Detailed())
		}

		got = renderText(t, v, size.w, size.h)
		assertContains(t, got, "modified", "created", bashTool, "a.txt", "b.txt",
			"[bash] bin.dat", "binary file", "bash — baseline limit exceeded")
	}
}

func TestRenderDiffTitleKeepsToolAndEmptyStateMentionsBash(t *testing.T) {
	v := &View{Data: fixture()}
	v.Open()

	v.Key("\r")
	v.ShowDiff("a.txt", []string{"@@ -1 +1 @@", "-old", "+new"})

	got := renderText(t, v, 140, 40)
	assertContains(t, got, "bash a.txt", "-old", "+new")

	empty := &View{Data: Data{Enabled: true, Tools: []string{"edit", "write"}}}
	empty.Open()

	got = renderText(t, empty, 119, 30)
	assertContains(t, got, "changes through bash")
}
