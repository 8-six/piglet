package subagent

import (
	"errors"
	"testing"
)

type fakeModels []map[string]any

func (f fakeModels) Find(provider, id string) (map[string]any, error) {
	if provider == "bad" {
		return nil, errBoom
	}

	for _, m := range f {
		if m["provider"] == provider && m["id"] == id {
			return m, nil
		}
	}

	return nil, nil //nolint:nilnil // the registry answers "not found" this way
}

func (f fakeModels) GetAvailable() ([]map[string]any, error) { return f, nil }

func TestSelectModel_ByQualifiedOrBareID(t *testing.T) {
	models := fakeModels{{"provider": "p", "id": "M"}}

	for _, spec := range []string{"p/M", "m", "P/m"} {
		found, name, err := selectModel(models, spec)
		if err != nil || found == nil || name == "" {
			t.Errorf("select(%q) = %v, %q, %v", spec, found, name, err)
		}
	}

	_, _, err := selectModel(models, "x")
	if !errors.Is(err, errModel) {
		t.Errorf("missing = %v", err)
	}

	_, _, err = selectModel(models, "bad/x")
	if !errors.Is(err, errBoom) {
		t.Errorf("registry error = %v", err)
	}
}
