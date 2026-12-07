package glob

import "testing"

func TestOptionPresets(t *testing.T) {
	if !Match("*", ".a/b", Command) || Match("*", ".a/b", Path) {
		t.Fatal("command and path presets should treat separators and dots differently")
	}
}
