package ctxwindow

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/style"
)

func opened(t *testing.T) *View {
	t.Helper()

	v := &View{Data: sample()}
	v.Open()

	return v
}

func render(v *View) string {
	area := dialog.Area{W: 90, Rows: 40}

	return ansi.Strip(strings.Join(v.Render(style.Palette{}, area, -1).Lines, "\n"))
}

func TestView_RenderShowsTheThreePages(t *testing.T) {
	v := opened(t)

	if got := render(v); !strings.Contains(got, "400 of 1k tokens used") || !strings.Contains(got, "Free space") {
		t.Fatalf("list:\n%s", got)
	}

	v.Choose(0)

	if got := render(v); !strings.Contains(got, "Largest items") || !strings.Contains(got, "read") {
		t.Errorf("preview:\n%s", got)
	}

	v.ShowItem("full text")

	if got := render(v); !strings.Contains(got, "full text") || v.Text() != "full text" {
		t.Errorf("reading:\n%s", got)
	}
}
