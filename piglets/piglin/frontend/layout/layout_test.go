package layout

import "testing"

// TestCompute_StacksThePanes checks that the chat sits above the editor and the editor ends on the last row.
func TestCompute_StacksThePanes(t *testing.T) {
	geo := Compute(120, 40, EditorRows)

	if geo.Chat.Bottom() != geo.Editor.Y {
		t.Fatalf("chat ends at %d, editor starts at %d", geo.Chat.Bottom(), geo.Editor.Y)
	}

	if geo.Editor.H != EditorRows || geo.Editor.Bottom() != 40 {
		t.Fatalf("editor %+v does not reach the terminal bottom", geo.Editor)
	}

	if geo.Chat.W != geo.Editor.W || geo.Chat.W != 120-2*2 {
		t.Fatalf("chat %+v and editor %+v differ in width", geo.Chat, geo.Editor)
	}
}

// TestCompute_ANarrowTerminalHasASmallerMargin checks the margins at the compact breakpoint.
func TestCompute_ANarrowTerminalHasASmallerMargin(t *testing.T) {
	for width, want := range map[int]int{Compact: 2, Compact - 1: 1} {
		if geo := Compute(width, 24, EditorRows); geo.Chat.X != want || geo.Chat.W != width-2*want {
			t.Errorf("at %d columns the chat is %+v", width, geo.Chat)
		}
	}
}

// TestCompute_NeverGoesNegative checks that a tiny terminal gives empty panes, not negative ones.
func TestCompute_NeverGoesNegative(t *testing.T) {
	geo := Compute(2, 1, EditorRows)

	for _, r := range []Rect{geo.Chat, geo.Editor} {
		if r.W < 0 || r.H < 0 {
			t.Fatalf("negative rect %+v in %+v", r, geo)
		}
	}
}

// TestCompute_PopupStaysAboveTheEditor checks that the autocomplete list ends where the editor area starts.
func TestCompute_PopupStaysAboveTheEditor(t *testing.T) {
	geo := Compute(120, 40, EditorRows)

	if p := Popup(geo, PopupRows); p.Bottom() != geo.Editor.Y || p.H != PopupRows+2 { // with its frame
		t.Fatalf("popup %+v, editor at %d", p, geo.Editor.Y)
	}
}
