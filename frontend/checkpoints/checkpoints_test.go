package checkpoints

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func now() time.Time { return time.UnixMilli(1_000_000_000) }

func sample() Data {
	ago := func(d time.Duration) int64 { return now().Add(-d).UnixMilli() }

	return Data{
		Enabled: true, Tools: []string{"edit", "write"}, Size: 2300,
		Checkpoints: []Checkpoint{
			{ID: 3, Label: "fix the parser", Time: ago(3 * time.Minute), Size: 1500, Files: []File{
				{Path: "parser.go", Change: "modified", Size: 1200},
				{Path: "parser_test.go", Change: "created", Size: 300},
			}},
			{ID: 1, Label: "first prompt", Time: ago(2 * time.Hour), Size: 800, Files: []File{
				{Path: "main.go", Change: "deleted", Size: 800},
			}},
		},
		Undone: []Checkpoint{{ID: 2, Label: "undone prompt", Time: ago(time.Hour), Files: []File{
			{Path: "x.go", Change: "modified"},
		}}},
	}
}

func opened(data Data) *View {
	v := &View{Data: data, Now: now()}
	v.Open()

	return v
}

func plain(b dialog.Block) string { return ansi.Strip(strings.Join(b.Lines, "\n")) }

func TestOpenResetsTheViewButKeepsTheReport(t *testing.T) {
	v := opened(sample())
	v.Key("\x1b[B")
	v.Key("\r")

	if !v.Detailed() || v.Cursor != 1 {
		t.Fatalf("setup: detailed %v, cursor %d", v.Detailed(), v.Cursor)
	}

	v.Open()

	if v.Detailed() || v.Cursor != 0 || len(v.Data.Checkpoints) != 2 || !v.Now.Equal(now()) {
		t.Errorf("open: detailed %v, cursor %d, checkpoints %d", v.Detailed(), v.Cursor, len(v.Data.Checkpoints))
	}
}

func TestTargetIsTheFocusedCheckpointOrTheOneOnShow(t *testing.T) {
	v := opened(sample())

	for _, want := range []int{3, 1, 2} {
		if got := v.Target(); got != want {
			t.Errorf("target = %d, want %d", got, want)
		}

		v.Key("\x1b[B")
	}

	if (&View{}).Target() != 0 {
		t.Error("an empty report has no target")
	}

	v.Open()
	v.Key("\x1b[B")
	v.Key("\r")
	v.Cursor = 0

	if got := v.Target(); got != 1 {
		t.Errorf("an open page targets its own checkpoint, got %d", got)
	}
}

func TestTitleShowsTheSummaryOnlyWithCheckpoints(t *testing.T) {
	text := plain(opened(sample()).Render(style.Palette{}, area(120, 40), -1))

	if !strings.Contains(text, "2 checkpoints · 2.2 KiB") {
		t.Errorf("title info\n%s", text)
	}

	text = plain(opened(Data{Enabled: true}).Render(style.Palette{}, area(120, 40), -1))
	if strings.Contains(text, " KiB") {
		t.Errorf("an empty report has no summary\n%s", text)
	}
}

func TestCutTruncatesWithAnEllipsis(t *testing.T) {
	if got := cut("abcdefghij", 6); ansi.StringWidth(got) != 6 || !strings.HasSuffix(got, style.Ellipsis) {
		t.Errorf("cut = %q", got)
	}

	if cut("abc", 6) != "abc" || cut("abc", -2) != "" {
		t.Error("short text stays, a negative width is empty")
	}
}

// area is a test pane width cells wide and rows tall, set at the left edge.
func area(w, h int) dialog.Area { return dialog.Area{W: w, Rows: h} }
