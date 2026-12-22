package frontend

import "testing"

func TestHotMap_HitsOnlyAboveTheMask(t *testing.T) {
	var m hotMap

	m.Add(hotTarget{ID: hotID("row", "1"), From: 0, To: 4})
	m.Add(hotTarget{ID: "empty", From: 2, To: 2})

	if m.At(0, 3) != "row:1" || m.At(0, 4) != "" || m.At(1, 0) != "" {
		t.Errorf("hits = %q %q", m.At(0, 3), m.At(0, 4))
	}
}

func TestHotMap_HoverEndsWhenItsTargetIsGone(t *testing.T) {
	var m hotMap

	m.Add(hotTarget{ID: hotID("row", "1"), From: 0, To: 4})

	if !m.SetHover("row:1") || m.SetHover("row:1") || m.HoverOf("row") != "1" || m.HoverOf("tab") != "" || m.Prune() {
		t.Error("hover is wrong")
	}

	m.Mask()

	if m.At(0, 0) != "" || !m.Prune() || m.Hover() != "" || m.Hovered("") {
		t.Error("a masked target can be hit")
	}
}
