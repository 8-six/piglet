package crushcheckpoints

import "testing"

func TestCommandCompletions(t *testing.T) {
	items, err := forceCompletions("f")
	if err != nil || len(items) != 1 || items[0].Value != "force" {
		t.Fatalf("completions = %v, %v", items, err)
	}

	items, err = restoreCompletions(&checkpoints{})("missing")
	if err != nil || len(items) != 0 {
		t.Fatalf("restore completions = %v, %v", items, err)
	}
}
