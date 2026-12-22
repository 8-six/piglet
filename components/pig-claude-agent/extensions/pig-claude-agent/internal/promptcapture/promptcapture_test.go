package promptcapture

import "testing"

func TestCaptures_EvictsTheLeastRecentlyUsed(t *testing.T) {
	c := NewCaptures(2, nil)
	for _, p := range []string{"one", "two"} {
		c.Record(p, Input{}, "")
	}

	c.Resolve("one")
	c.Record("three", Input{}, "")

	for key, want := range map[string]bool{"one": true, "two": false, "three": true, "": false} {
		if _, ok := c.Resolve(key); ok != want {
			t.Errorf("Resolve(%q) = %v", key, ok)
		}
	}

	if c.Size() != 2 || NewCaptures(0, nil).limit != defaultLimit {
		t.Errorf("size = %d", c.Size())
	}
}

func TestCaptures_RecordCopiesItsInput(t *testing.T) {
	c := NewCaptures(0, nil)
	in := Input{Sections: []Section{{Name: "n", Text: "before"}}}
	c.Record("p", in, "turn_start")
	in.Sections[0].Text = "after"

	got, _ := c.Resolve("p")
	if got.Sections[0].Text != "before" || got.Source != "turn_start" {
		t.Errorf("capture = %+v", got)
	}
}
