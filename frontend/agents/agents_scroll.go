package agents

import "github.com/8-six/pig-crush/frontend/dialog"

// hits names the item rows in view; a detail page has none.
func (v *View) hits(l layout) *dialog.ListHit {
	if v.Detailed() {
		return nil
	}

	return v.Hits(l.rowAt)
}
