package frontend

import (
	"testing"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/keys"
)

func TestSelectionSpanBelongsToItsText(t *testing.T) {
	sel := composerSel{active: true, anchor: 5, cursor: 2, text: "hello"}

	if from, to := sel.span("hello"); from != 2 || to != 5 {
		t.Errorf("span = %d..%d, want 2..5 whichever end the cursor is", from, to)
	}

	if from, to := sel.span("other"); from != 0 || to != 0 {
		t.Errorf("span over other text = %d..%d", from, to)
	}
}

func TestSelectionSurvivesTheFrameRightAfterAKey(t *testing.T) {
	s := &session{sel: composerSel{active: true, text: "old", at: time.Now()}}
	s.forgetSelection(fe.Editor{Text: "new"})

	if !s.sel.active {
		t.Fatal("the selection went with the frame right after the key")
	}

	s.sel.at = time.Now().Add(-2 * selectionTrust)
	s.forgetSelection(fe.Editor{Text: "new"})

	if s.sel.active {
		t.Error("the selection outlived other text")
	}
}

func TestKeyKinds(t *testing.T) {
	for _, tt := range []struct {
		name        keys.Name
		block, move bool
	}{
		{keys.Left, true, true},
		{keys.Backspace, true, false},
		{keys.Up, false, true},
		{keys.Enter, false, false},
	} {
		key := keys.Key{Name: tt.name}
		if isBlockKey(key) != tt.block || isMove(key) != tt.move {
			t.Errorf("%v: block %v move %v", tt.name, isBlockKey(key), isMove(key))
		}
	}
}
