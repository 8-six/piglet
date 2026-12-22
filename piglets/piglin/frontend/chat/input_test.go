package chat

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestScroll_DetachesUntilTheBottom(t *testing.T) {
	c := Chat{total: 100, height: 10, top: 90}

	if !c.HandleKey("\x1b[5~") || c.view.top(c.total, c.height) != 81 {
		t.Errorf("page up = %d", c.view.offset)
	}

	c.Press(KeyTop)
	c.Press(KeyPageDown)
	c.Press(KeyBottom)

	if c.view.detached || c.HandleKey("x") || c.HandleKey("\x1b[1;5H") {
		t.Error("the view did not return to the bottom")
	}
}

func TestTarget_IsTheRowUnderThePointer(t *testing.T) {
	c := Chat{top: 1, targets: []string{"a", "", "b"}}

	if id, ok := c.Target(1); !ok || id != "b" || c.Top() != 1 {
		t.Errorf("target = %q", id)
	}

	for _, row := range []int{0, 5, -5} {
		if _, ok := c.Target(row); ok {
			t.Errorf("row %d has a target", row)
		}
	}
}

func TestNotices_TogglesAndResourceListings(t *testing.T) {
	if !toggleNotice(fe.Toast{Text: "Tool output: expanded"}) || toggleNotice(fe.Footer{}) {
		t.Error("toggle notices are wrong")
	}

	if !resourceListing(fe.Lines{Lines: []string{"[Skills]", "  a"}}) || resourceListing(fe.Lines{Lines: []string{"x"}}) {
		t.Error("resource listings are wrong")
	}

	if talks(fe.Toast{}) || !talks(fe.ToolCard{}) || talks(fe.Lines{Lines: []string{"x"}}) {
		t.Error("talks is wrong")
	}
}
