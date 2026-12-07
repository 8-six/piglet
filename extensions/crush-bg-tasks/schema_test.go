package crushbash

import (
	"encoding/json"
	"testing"
)

func TestTabWireNames(t *testing.T) {
	page := Tab{
		ID: "id", Title: "T", Order: 7, File: "/f",
		Groups: []TabGroup{{Title: "g", Fields: []TabField{
			{Key: "k", Label: "L", Help: "h", Type: "int", Min: 1, Max: 2, Default: 3},
		}}},
	}

	data, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}

	const want = `{"id":"id","title":"T","order":7,"file":"/f","groups":[{"title":"g","fields":[` +
		`{"key":"k","label":"L","help":"h","type":"int","min":1,"max":2,"default":3}]}]}`
	if string(data) != want {
		t.Fatalf("page = %s, want %s: the frontend reads these names", data, want)
	}
}
