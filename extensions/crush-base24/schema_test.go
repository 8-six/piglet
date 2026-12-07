package crushbase24

import (
	"encoding/json"
	"testing"
)

func TestEntryWireNames(t *testing.T) {
	data, err := json.Marshal(Entry{Name: "Example", Author: "A", Dark: true, Swatch: []string{"#abcdef"}})
	if err != nil {
		t.Fatal(err)
	}

	const want = `{"name":"Example","author":"A","dark":true,"swatch":["#abcdef"]}`
	if string(data) != want {
		t.Fatalf("entry = %s, want %s: the frontend reads these names", data, want)
	}
}
