package ccsession

import (
	"regexp"
	"testing"
)

func TestRandomUUID_IsVersion4(t *testing.T) {
	shape := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	seen := map[string]bool{}

	for range 20 {
		id, err := randomUUID()
		if err != nil || !shape.MatchString(id) || seen[id] {
			t.Fatalf("uuid = %q, %v", id, err)
		}

		seen[id] = true
	}
}

func TestSameUUID_Nils(t *testing.T) {
	a, b, c := "x", "x", "y"

	if !sameUUID(nil, nil) || sameUUID(&a, nil) || !sameUUID(&a, &b) || sameUUID(&a, &c) {
		t.Error("sameUUID compares wrongly")
	}

	if describeUUID(nil) != "null" || describeUUID(&a) != "x" {
		t.Error("describeUUID words a uuid wrongly")
	}
}
