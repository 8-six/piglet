package checkpoints

import "github.com/8-six/pig-crush/frontend/dialog"

// hits names the item rows in view; the diff page has none.
func (v *View) hits(l layout) *dialog.ListHit {
	if v.Diffing() {
		return nil
	}

	return v.Hits(l.rowAt)
}
