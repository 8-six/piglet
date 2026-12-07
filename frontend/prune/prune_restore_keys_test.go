package prune

import "testing"

func TestRestoreKeys(t *testing.T) {
	r := restoreFixture()
	r.Open()

	if act, taken := r.Key("\x1b[B"); act != None || !taken || r.Target() != "old" {
		t.Fatalf("down = %v %v, target %q", act, taken, r.Target())
	}

	if act, _ := r.Key("\r"); act != Bring {
		t.Errorf("enter = %v, want Bring", act)
	}

	if act, _ := r.Key("\x1b"); act != Close {
		t.Errorf("esc = %v, want Close", act)
	}

	if _, taken := r.Key("\x03"); taken {
		t.Error("ctrl+c must reach PiG")
	}

	var empty Restore
	if act, _ := empty.Key("\r"); act != None {
		t.Errorf("enter with nothing pruned = %v, want None", act)
	}
}

func TestRestoreClickAndWheel(t *testing.T) {
	r := restoreFixture()

	if !r.Click(1) || r.Target() != "old" {
		t.Errorf("click 1 targets %q, want old", r.Target())
	}

	if r.Click(5) {
		t.Error("a click below the rows took a row")
	}

	r.Scroll(-9)

	if r.Target() != "new" {
		t.Errorf("wheel up to the top targets %q", r.Target())
	}
}
