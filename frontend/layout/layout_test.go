package layout

import "testing"

// TestComputeStacksThePanes checks that the chat sits above the editor area and the help row under both.
func TestComputeStacksThePanes(t *testing.T) {
	geo := Compute(120, 40, EditorRows)

	if geo.Chat.Bottom() != geo.Editor.Y {
		t.Fatalf("chat ends at %d, editor starts at %d", geo.Chat.Bottom(), geo.Editor.Y)
	}

	if geo.Editor.H != EditorRows || geo.Editor.Bottom() > geo.Status.Y {
		t.Fatalf("editor %+v overlaps the status %+v", geo.Editor, geo.Status)
	}

	if geo.Chat.W != geo.Editor.W || geo.Chat.W != 120-3 {
		t.Fatalf("chat %+v and editor %+v differ in width", geo.Chat, geo.Editor)
	}
}

// TestComputeNeverGoesNegative checks that a tiny terminal gives empty panes, not negative ones.
func TestComputeNeverGoesNegative(t *testing.T) {
	geo := Compute(2, 1, EditorRows)

	for _, r := range []Rect{geo.Chat, geo.Editor, geo.Status} {
		if r.W < 0 || r.H < 0 {
			t.Fatalf("negative rect %+v in %+v", r, geo)
		}
	}
}

// TestPopupStaysAboveTheEditor checks that the autocomplete list ends where the editor area starts.
func TestPopupStaysAboveTheEditor(t *testing.T) {
	geo := Compute(120, 40, EditorRows)

	if p := Popup(geo, PopupRows); p.Bottom() != geo.Editor.Y || p.H != PopupRows {
		t.Fatalf("popup %+v, editor at %d", p, geo.Editor.Y)
	}
}
