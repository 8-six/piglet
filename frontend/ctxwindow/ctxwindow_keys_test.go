package ctxwindow

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestContextKeys(t *testing.T) {
	v := viewOf("blocks")

	if act, _ := v.Key("\x1b[B"); act != None || v.Cursor != 1 {
		t.Errorf("down: cursor = %d", v.Cursor)
	}

	v.Key("\r")

	if !v.Previewing() {
		t.Error("enter on a category should open its preview")
	}

	if act, _ := v.Key("\x7f"); act != None || v.Previewing() {
		t.Error("backspace should go back to the list")
	}

	v.Key("w")

	if v.Basis != OfContent {
		t.Error("w should switch to content percentages")
	}

	v.Key("z")

	if !v.Zoom {
		t.Error("z should zoom")
	}
}

func TestContextActions(t *testing.T) {
	tests := map[string]Action{"c": Copy, "r": Refresh, "\x1b": Close, "q": Close}

	for key, want := range tests {
		v := viewOf("blocks")

		if act, taken := v.Key(key); act != want || !taken {
			t.Errorf("%q = %v, want %v", key, act, want)
		}
	}

	if _, taken := viewOf("blocks").Key("\x03"); taken {
		t.Error("ctrl+c must reach PiG")
	}
}

func TestContextEscLeavesThePreviewFirst(t *testing.T) {
	v := viewOf("blocks")
	v.Key("\x1b[B")
	v.Key("\r")

	if act, _ := v.Key("\x1b"); act != None || v.Previewing() {
		t.Errorf("esc on the preview = %v, preview %v", act, v.Previewing())
	}

	if act, _ := v.Key("\x1b"); act != Close {
		t.Errorf("esc on the list = %v", act)
	}
}

func TestContextRowsAreClickable(t *testing.T) {
	block := viewOf("blocks").Render(style.Palette{}, area(120, 40), -1)
	if block.List == nil {
		t.Fatal("no list hit")
	}

	for i, id := range block.List.Rows {
		if id == "2" {
			line := ansi.Strip(block.Lines[block.List.Top+i])
			if !strings.Contains(line, "User messages") {
				t.Errorf("row of item 2 is %q", line)
			}

			return
		}
	}

	t.Error("item 2 has no row")
}

func TestContextChildrenStayVisibleAndRowsOpenPreview(t *testing.T) {
	v := viewOf("off")

	out := plain(v.Render(style.Palette{}, area(120, 60), -1))
	if !strings.Contains(out, "bash") || strings.Contains(out, "▾") || strings.Contains(out, "›") {
		t.Errorf("unexpected list: %s", out)
	}

	v.Click(1)

	if !v.Previewing() {
		t.Error("click should open preview")
	}
}
