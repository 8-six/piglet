package modelpolicy

import "testing"

func TestPendingEntriesAreValidCatalogEntriesWithAnID(t *testing.T) {
	entries := pendingEntries()
	if len(entries) == 0 {
		t.Fatal("no pending entries")
	}

	for _, e := range entries {
		if id, _ := e["id"].(string); id == "" || e["provider"] != "anthropic" || e["reasoning"] != true {
			t.Errorf("entry = %v", e)
		}
	}
}

func TestPendingEntriesReachTheCatalog(t *testing.T) {
	ids := map[string]bool{}
	for _, e := range Catalog() {
		ids[mustAs[string](t, e["id"])] = true
	}

	for _, e := range pendingEntries() {
		if !ids[mustAs[string](t, e["id"])] {
			t.Errorf("%v is pending but missing from Catalog", e["id"])
		}
	}
}
