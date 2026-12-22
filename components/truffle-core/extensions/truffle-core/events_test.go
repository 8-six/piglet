package trufflecore

import (
	"slices"
	"testing"
)

func TestState_StoreSettingsTabSortsByOrder(t *testing.T) {
	t.Parallel()

	s := &state{}
	for _, page := range []map[string]any{{"id": "b", "order": 2}, {"id": "a", "order": 3}, {"order": 1}} {
		err := s.storeSettingsTab(page)
		if err != nil {
			t.Fatal(err)
		}
	}

	var ids []string

	for _, raw := range s.settingsTabs() {
		var tab settingsTab
		if decode(raw, &tab) {
			ids = append(ids, tab.ID)
		}
	}

	if !slices.Equal(ids, []string{"b", "a"}) {
		t.Errorf("ids = %v", ids)
	}
}

func TestState_StoreTodosAndQuota(t *testing.T) {
	t.Parallel()

	s := &state{}

	err := s.storeTodos(map[string]any{"todos": []any{map[string]any{"content": "a"}}})
	if err != nil || len(s.todos) != 1 {
		t.Fatalf("todos = %v, %v", s.todos, err)
	}

	err = s.storeQuota(map[string]any{"provider": "p", "windows": []any{map[string]any{}}})
	if err != nil || s.quotaRaw("p") == nil || s.quotaRaw("q") != nil {
		t.Errorf("quotas = %v, %v", s.quotas, err)
	}
}
