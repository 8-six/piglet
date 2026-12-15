package modelpolicy

import "testing"

func TestCatalogIsSharedAndEveryEntryIsUsable(t *testing.T) {
	list := Catalog()
	if len(list) == 0 || CatalogSource == "" {
		t.Fatalf("%d entries from %q", len(list), CatalogSource)
	}

	if &Catalog()[0] != &list[0] {
		t.Error("Catalog built its list twice")
	}

	seen := map[string]bool{}

	for _, e := range list {
		id, _ := e["id"].(string)
		if id == "" || seen[id] {
			t.Errorf("entry id %q is empty or listed twice", id)
		}

		seen[id] = true

		if window, _ := e["contextWindow"].(float64); window <= 0 {
			t.Errorf("%s: contextWindow = %v", id, e["contextWindow"])
		}
	}
}
