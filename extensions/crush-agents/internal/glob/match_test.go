package glob

import "testing"

func TestMatchUnicodeCase(t *testing.T) {
	if !Match("Ä?", "äx", Options{NoCase: true}) || Match("Ä?", "ä/", Options{NoCase: true}) {
		t.Fatal("case folding or path separator matching failed")
	}
}
