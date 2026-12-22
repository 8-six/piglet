package pigopenkodo

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-openkodo/internal/catalog"
)

func TestRoot_CutsTheVersionPath(t *testing.T) {
	for set, want := range map[string]string{"": defaultRoot, "http://h/v1/": "http://h", "http://h": "http://h"} {
		t.Setenv(baseVariable, set)

		if got := root(); got != want {
			t.Errorf("root(%q) = %q", set, got)
		}
	}
}

func TestKey_PrefersTheStoredOne(t *testing.T) {
	t.Setenv(keyVariable, "env")

	if key(nil) != "env" || key(sdk.NewCredential("key", "$X")) != "env" || key(sdk.NewCredential("key", "k")) != "k" {
		t.Error("wrong key")
	}
}

func TestRefresh_StoresTheLiveCatalogAndRestoresIt(t *testing.T) {
	t.Parallel()

	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"models":[{"code":"live"}]}`))
	}))
	t.Cleanup(s.Close)

	run := refresh(catalog.Client{Root: s.URL})

	var stored map[string]any

	models, err := run(sdk.RefreshModelsContext{AllowNetwork: true, Publish: func(p sdk.ModelsPublication) (bool, error) {
		return true, json.Unmarshal(p.Persist, &stored)
	}})
	if err != nil || len(models) != 1 {
		t.Fatalf("models = %v, %v", models, err)
	}

	restored, err := run(sdk.RefreshModelsContext{Stored: stored})
	if err != nil || len(restored) != 1 || restored[0]["id"] != "live" {
		t.Errorf("restored = %v, %v", restored, err)
	}

	fallback, err := run(sdk.RefreshModelsContext{})
	if err != nil || len(fallback) < 2 {
		t.Errorf("fallback = %v, %v", fallback, err)
	}
}
