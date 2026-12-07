package crushcacheawareprune

import "testing"

func TestPruneCompletions(t *testing.T) {
	items, err := pruneCompletions("O")
	if err != nil || len(items) != 2 || items[0].Value != "on" || items[1].Value != "off" || items[0].Description == "" {
		t.Fatalf("completions: %v, %v", items, err)
	}
}
