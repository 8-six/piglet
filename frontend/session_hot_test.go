package frontend

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestMapFindsTargetsAndForgetsThemOnReset(t *testing.T) {
	var m hotMap

	m.Add(hotTarget{ID: "a", Row: 3, From: 10, To: 14})
	m.Add(hotTarget{ID: "empty", Row: 3, From: 20, To: 20})

	tests := []struct {
		row, col int
		want     string
	}{
		{3, 10, "a"}, {3, 13, "a"}, {3, 14, ""}, {3, 9, ""}, {4, 10, ""}, {3, 20, ""},
	}

	for _, tt := range tests {
		if got := m.At(tt.row, tt.col); got != tt.want {
			t.Errorf("At(%d, %d) = %q, want %q", tt.row, tt.col, got, tt.want)
		}
	}

	m.Reset()

	if got := m.At(3, 10); got != "" {
		t.Errorf("At after Reset = %q, want none", got)
	}
}

func TestHoverReportsChangesOnly(t *testing.T) {
	var m hotMap

	if !m.SetHover("a") || m.SetHover("a") || !m.Hovered("a") || m.Hovered("") {
		t.Error("SetHover or Hovered misreport")
	}
}

func TestPaintShiftsOnlyWhenHovered(t *testing.T) {
	var m hotMap

	p := style.Palette{style.FgMostSubtle: "#102030", style.FgBase: "#f0f0f0"}
	rest := m.Paint(p, "a", style.FgMostSubtle, "x")

	m.SetHover("a")

	if lit := m.Paint(p, "a", style.FgMostSubtle, "x"); rest == lit || !strings.Contains(lit, "x") {
		t.Errorf("rest %q and hovered %q should differ", rest, lit)
	}

	if other := m.Paint(p, "b", style.FgMostSubtle, "x"); other != rest {
		t.Errorf("another target is painted %q, want %q", other, rest)
	}
}

func TestIDSplitsIntoKindAndName(t *testing.T) {
	tests := []struct{ id, kind, name string }{
		{hotID("skill", "go-style"), "skill", "go-style"},
		{hotID("row", "a:b"), "row", "a:b"},
		{"model", "model", ""},
	}

	for _, tt := range tests {
		if kind, name := hotSplit(tt.id); kind != tt.kind || name != tt.name {
			t.Errorf("Split(%q) = (%q, %q), want (%q, %q)", tt.id, kind, name, tt.kind, tt.name)
		}
	}
}

func TestMaskHidesWhatLiesUnderAnOverlay(t *testing.T) {
	var m hotMap

	m.Add(hotTarget{ID: "card", Row: 1, From: 0, To: 10})
	m.Mask()
	m.Add(hotTarget{ID: "row", Row: 2, From: 0, To: 10})

	if got := m.At(1, 5); got != "" {
		t.Errorf("a masked target answered %q", got)
	}

	if got := m.At(2, 5); got != "row" {
		t.Errorf("At over the overlay = %q, want row", got)
	}

	m.Reset()
	m.Add(hotTarget{ID: "card", Row: 1, From: 0, To: 10})

	if got := m.At(1, 5); got != "card" {
		t.Errorf("Reset kept the mask: %q", got)
	}
}

func TestHoverOfAndRebuildPerFrame(t *testing.T) {
	var m hotMap

	m.Add(hotTarget{ID: hotID("skill", "a"), Row: 0, From: 0, To: 4})
	m.SetHover(m.At(0, 1))

	if m.HoverOf("skill") != "a" || m.HoverOf("section") != "" {
		t.Errorf("HoverOf = %q / %q", m.HoverOf("skill"), m.HoverOf("section"))
	}

	m.Reset()

	if m.Hover() == "" {
		t.Error("Reset must keep the hover: the next frame registers the same target again")
	}

	m.Add(hotTarget{ID: hotID("skill", "a"), Row: 5, From: 0, To: 4})

	if !m.Hovered(hotID("skill", "a")) || m.At(0, 1) != "" || m.At(5, 1) != hotID("skill", "a") {
		t.Error("the rebuilt frame must hit the new row and keep the hover")
	}
}
