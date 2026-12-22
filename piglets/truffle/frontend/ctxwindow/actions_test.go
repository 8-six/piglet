package ctxwindow

import "testing"

func TestView_KeysWalkTheLevels(t *testing.T) {
	v := opened(t)
	v.Key("\x1b[B")
	v.Key("\r")

	if !v.Previewing() {
		t.Fatal("enter did not open the preview")
	}

	if path, ok := v.ItemPath(); !ok || path != "/p" {
		t.Errorf("path = %q, %v", path, ok)
	}

	if act, _ := v.Key("\r"); act != OpenItem {
		t.Errorf("enter = %v", act)
	}
}

func TestView_BackLeavesTheReadingPageFirst(t *testing.T) {
	v := opened(t)
	v.Choose(0)
	v.ShowItem("x")

	if !v.Reading() || v.ClickItem(1) {
		t.Error("the reading page takes item clicks")
	}

	v.Key("\x1b")

	if v.Reading() || !v.Previewing() || !v.ClickItem(1) || v.ClickItem(9) {
		t.Error("back did not return to the preview")
	}

	v.Key("\x7f")

	if act, _ := v.Key("\x1b"); v.Previewing() || act != Close {
		t.Errorf("esc = %v", act)
	}
}

func TestView_AChildLimitsThePreview(t *testing.T) {
	v := opened(t)
	v.Click(2)

	got := v.preview()
	if v.child != "bash" || len(got) != 1 || got[0].Title != "bash" {
		t.Errorf("child %q, preview %+v", v.child, got)
	}

	v.Choose(9)

	if v.child != "bash" {
		t.Error("an unknown category was chosen")
	}
}
