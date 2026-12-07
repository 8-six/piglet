package store

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestTurnJSONRoundTrip(t *testing.T) {
	want := Turn{
		ID: 1, Label: "prompt", Files: []File{{Path: "/a", Before: "old", After: "new"}},
		Skipped: []Skip{{Path: "/b", Reason: "large"}},
	}

	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}

	var got Turn

	err = json.Unmarshal(data, &got)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("turn = %#v, want %#v", got, want)
	}
}
