package frontend

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestArrangeKeepsBuiltinsFirstAndNamesTheRest(t *testing.T) {
	entries := map[string]themeEntry{
		"base24-b": {Name: "Zebra", Author: "Ann"},
		"base24-a": {Name: "apple", Author: "Bob"},
	}

	sel := fe.Selector{Items: []fe.SelectorItem{
		{ID: "automatic", Label: "automatic"},
		{ID: "base24-b", Label: "base24-b"},
		{ID: "base24-a", Label: "base24-a"},
		{ID: "dark", Label: "dark", Checked: true},
		{ID: "light", Label: "light"},
	}}

	got := themeArrange(sel, entries)

	order := make([]string, 0, len(got.Items))

	for _, item := range got.Items {
		order = append(order, item.Label+"|"+item.Detail)
	}

	want := []string{"automatic|", "dark|", "light|", "apple|Bob", "Zebra|Ann"}
	if !slices.Equal(order, want) {
		t.Errorf("order = %v, want %v", order, want)
	}

	if sel.Items[1].Label != "base24-b" {
		t.Error("Arrange changed the selector it was given")
	}
}

func TestArrangeLeavesOtherSelectorsAlone(t *testing.T) {
	sel := fe.Selector{Items: []fe.SelectorItem{{ID: "b", Label: "b"}, {ID: "a", Label: "a"}}}

	got := themeArrange(sel, map[string]themeEntry{"base24-a": {Name: "A"}})
	if got.Items[0].ID != "b" {
		t.Errorf("a selector without themes was reordered: %v", got.Items)
	}
}

func TestIndexReadsAgainOnlyWhenTheFileChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.json")

	var index themeIndex

	if got := index.Read(path); got != nil {
		t.Errorf("missing file gave %v", got)
	}

	err := os.WriteFile(path, []byte(`{"x":{"name":"X","author":"Y","swatch":["#000000"]}}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if got := index.Read(path); got["x"].Name != "X" || got["x"].Swatch[0] != "#000000" {
		t.Errorf("entries = %v", got)
	}
}
