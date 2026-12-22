package agents

import (
	"testing"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/style"
)

func TestView_OpenDetailAndCloseByKeys(t *testing.T) {
	v := &View{Data: sample()}
	v.Open()

	area := dialog.Area{W: 90, Rows: 24}
	if block := v.Render(style.Palette{}, area, -1); block.List == nil {
		t.Fatal("the list is not clickable")
	}

	v.Key("\x1b[B")

	if v.Target() != "plan-b-2" {
		t.Errorf("target = %q", v.Target())
	}

	v.Click(2)

	if !v.Detailed() || v.Target() != "plan" {
		t.Fatalf("detail target = %q", v.Target())
	}

	if block := v.Render(style.Palette{}, area, -1); block.List != nil {
		t.Error("a page has a list")
	}

	if act, taken := v.Key("\x7f"); act != None || !taken || v.Detailed() {
		t.Error("backspace did not go back")
	}

	if act, _ := v.Key("\x1b"); act != Close {
		t.Errorf("esc = %v", act)
	}

	if _, taken := v.Key("\x03"); taken {
		t.Error("ctrl+c was taken")
	}
}

func TestView_EmptyHasNoTarget(t *testing.T) {
	v := &View{}
	v.Click(0)
	v.activate()

	if v.Target() != "" || v.Detailed() {
		t.Errorf("target = %q", v.Target())
	}
}
