package permission

import "testing"

func TestParseActionAndUnattended(t *testing.T) {
	a, err := ParseAction("ask")
	if err != nil || a != Ask || a.Unattended() != Deny {
		t.Fatalf("ask = %q, %v", a, err)
	}

	_, err = ParseAction("unknown")
	if err == nil {
		t.Fatal("unknown action accepted")
	}
}
