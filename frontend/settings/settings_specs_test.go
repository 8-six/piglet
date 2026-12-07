package settings

import "testing"

func TestSpecsHaveUniqueIDsAndHelp(t *testing.T) {
	seen := map[string]bool{}

	for _, sp := range Specs() {
		if seen[sp.ID] {
			t.Errorf("setting %q is listed twice", sp.ID)
		}

		seen[sp.ID] = true

		if sp.Help == "" || sp.Label == "" {
			t.Errorf("setting %q has no label or help", sp.ID)
		}
	}
}

func TestNumberSpecStoresZeroForItsDefault(t *testing.T) {
	cur := Settings{ToolLines: 30}

	err := spec(t, "toolLines").Apply(&cur, "10")
	if err != nil {
		t.Fatal(err)
	}

	if cur.ToolLines != 0 {
		t.Errorf("ToolLines = %d, want 0 so the key is omitted", cur.ToolLines)
	}
}
