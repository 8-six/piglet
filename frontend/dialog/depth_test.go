package dialog

import "testing"

func TestDepthBackLeavesOneLevelAtATime(t *testing.T) {
	var d Depth

	d.Push()
	d.Push()

	for i, wantClosed := range []bool{false, false, true} {
		if got := d.Back(); got != wantClosed {
			t.Fatalf("Back %d = %v, want %v", i, got, wantClosed)
		}
	}

	if d.Deep() {
		t.Error("still deep after leaving every level")
	}
}

func TestDepthLevelCountsThePagesDown(t *testing.T) {
	var d Depth

	d.Push()
	d.Push()

	if d.Level() != 2 {
		t.Fatalf("level = %d, want 2", d.Level())
	}

	d.Back()

	if d.Level() != 1 {
		t.Errorf("after back level = %d, want 1", d.Level())
	}
}
