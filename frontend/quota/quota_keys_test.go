package quota

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestQuotaExpandedAndDepth(t *testing.T) {
	v := viewOf(sample())
	v.Render(style.Palette{}, area(50), -1)
	v.Key(" ")
	v.Key("\x1b[C")

	text := plain(v.Render(style.Palette{}, area(50), -1))
	if !strings.Contains(text, "Weekly") || strings.Contains(text, "space fold") {
		t.Errorf("sections should stay expanded: %s", text)
	}

	v.Key("\r")

	if !v.Detailed() {
		t.Fatal("enter on a window should open its detail page")
	}

	if detail := plain(v.Render(style.Palette{}, area(50), -1)); !strings.Contains(detail, "Resets at") ||
		!strings.Contains(detail, "esc back") {
		t.Errorf("detail page\n%s", detail)
	}

	if act, _ := v.Key("\x1b"); act != None || v.Detailed() {
		t.Error("esc on the detail page should go back, not close")
	}

	if act, _ := v.Key("\x1b"); act != Close {
		t.Error("esc on the first page should close")
	}
}

func TestQuotaClickAndCopy(t *testing.T) {
	v := viewOf(sample())
	block := v.Render(style.Palette{}, area(50), -1)

	if block.List == nil || len(block.List.Rows) == 0 {
		t.Fatal("the list has no clickable rows")
	}

	v.Click(0)

	if !v.Detailed() {
		t.Error("a click on a window should open its details")
	}

	v.Key("\x1b")

	if act, _ := v.Key("c"); act != Copy {
		t.Error("c should copy")
	}

	v.Render(style.Palette{}, area(50), -1)

	if !strings.Contains(v.Text(), "Plan usage") {
		t.Errorf("copied text = %q", v.Text())
	}
}
