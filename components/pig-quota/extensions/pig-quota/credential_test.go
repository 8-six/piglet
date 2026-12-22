package pigquota

import (
	"errors"
	"testing"
)

var errFake = errors.New("broken")

type fakeRegistry struct {
	stored  string
	models  []map[string]any
	listErr error
}

//nolint:revive // the SDK's name
func (f fakeRegistry) GetApiKeyForProvider(string) *string { return &f.stored }

func (f fakeRegistry) GetAll() ([]map[string]any, error) { return f.models, f.listErr }

//nolint:revive // the SDK's name
func (fakeRegistry) GetApiKeyAndHeaders(m map[string]any) (map[string]any, error) {
	if m["id"] == "broken" {
		return nil, errFake
	}

	provider, _ := m["provider"].(string)

	return map[string]any{"apiKey": "from-" + provider}, nil
}

func TestAPIKey_AsksAModelWhenTheProviderLookupIsEmpty(t *testing.T) {
	t.Parallel()

	models := []map[string]any{{"provider": "other"}, {"provider": "p"}}

	for want, reg := range map[string]fakeRegistry{
		"stored": {stored: "stored"},
		"from-p": {models: models},
		"":       {listErr: errFake},
	} {
		if got := apiKey(reg, "p"); got != want {
			t.Errorf("key = %q, want %q", got, want)
		}
	}

	if apiKey(fakeRegistry{models: []map[string]any{{"provider": "p", "id": "broken"}}}, "p") != "" {
		t.Error("a failed lookup gave a key")
	}

	if apiKey(fakeRegistry{}, "p") != "" {
		t.Error("an unknown provider gave a key")
	}
}
