package sessionlog

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestPick_KeepsSessionOrder(t *testing.T) {
	entries := []json.RawMessage{[]byte(`{"id":"a"}`), []byte(`{"id":"b"}`), []byte(`bad`), []byte(`{"id":"c"}`)}

	got := pick(entries, []string{"c", "a", "gone"})
	if len(got) != 2 || string(got[0]) != `{"id":"a"}` || string(got[1]) != `{"id":"c"}` {
		t.Fatalf("pick = %s", got)
	}
}

func TestIDsAfter(t *testing.T) {
	branch := []sdk.BranchEntry{{ID: "a"}, {ID: "b"}, {ID: "c"}}

	for last, want := range map[string][]string{"a": {"b", "c"}, "c": {}, "": {"a", "b", "c"}, "x": {"a", "b", "c"}} {
		ids, found := IDsAfter(branch, last)
		if !slices.Equal(ids, want) || found != (last == "a" || last == "c") {
			t.Errorf("IDsAfter(%q) = %v, %v", last, ids, found)
		}
	}
}
