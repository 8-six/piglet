package subagent

import (
	"errors"
	"testing"
)

type modelCatalog struct {
	models []map[string]any
	err    error
}

func (c modelCatalog) Find(provider, id string) (map[string]any, error) {
	if c.err != nil {
		return nil, c.err
	}

	for _, m := range c.models {
		if m["provider"] == provider && m["id"] == id {
			return m, nil
		}
	}

	return nil, nil //nolint:nilnil // The SDK returns nil when a model is absent.
}
func (c modelCatalog) GetAvailable() ([]map[string]any, error) { return c.models, c.err }
func TestSelectModel(t *testing.T) {
	c := modelCatalog{models: []map[string]any{{"provider": "p", "id": "Model"}}}
	for _, spec := range []string{"p/Model", "model", "P/MODEL"} {
		got, name, err := selectModel(c, spec)
		if err != nil || got == nil || name != "p/Model" {
			t.Fatalf("%s: %v %q %v", spec, got, name, err)
		}
	}

	_, _, err := selectModel(c, "missing")
	if !errors.Is(err, errModel) {
		t.Fatalf("missing: %v", err)
	}

	failure := errModel

	_, _, err = selectModel(modelCatalog{err: failure}, "p/x")
	if !errors.Is(err, failure) {
		t.Fatalf("failure: %v", err)
	}
}
