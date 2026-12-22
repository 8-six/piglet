package completion

import "testing"

func TestFilter_DropsTheExactMatch(t *testing.T) {
	items := []Item{{Value: "Status"}, {Value: "stop"}, {Value: "run"}}

	if got := Filter(" ST ", items); len(got) != 2 {
		t.Errorf("Filter = %v", got)
	}

	if got := Filter("stop", items); len(got) != 0 {
		t.Errorf("an exact match was offered: %v", got)
	}
}
