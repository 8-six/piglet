package glob

import "testing"

func TestRuneRange(t *testing.T) {
	r := runeRange{lo: 'a', hi: 'c'}
	if !r.has('a') || !r.has('c') || r.has('d') {
		t.Fatal("range should include both endpoints and exclude values outside")
	}
}
