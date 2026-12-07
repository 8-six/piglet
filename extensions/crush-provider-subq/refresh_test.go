package crushprovidersubq

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestRefreshListsTheModelsOfTheKey(t *testing.T) {
	var method, auth, path string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, auth, path = r.Method, r.Header.Get("Authorization"), r.URL.Path
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"subq-savant-9","name":"SubQ Savant 9"}]}`))
	}))
	defer srv.Close()

	got, err := refresh(sdk.RefreshModelsContext{
		AllowNetwork: true, BaseURL: srv.URL, Signal: context.Background(),
		Credential: sdk.NewCredential("type", "api_key", "key", "k1"),
	})
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}

	if method != http.MethodGet || auth != "Bearer k1" || path != "/models" {
		t.Errorf("request = %s %s %q, want GET /models with the key", method, path, auth)
	}

	if len(got) != 1 || got[0]["id"] != "subq-savant-9" || got[0]["name"] != "SubQ Savant 9" {
		t.Errorf("models = %v", got)
	}
}

func TestRefreshKeepsTheListWhenItCannotHelp(t *testing.T) {
	calls := 0
	status := http.StatusOK

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++

		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"data":[{"id":"subq-snap-1.1"}]}`))
	}))
	defer srv.Close()

	got, err := refresh(sdk.RefreshModelsContext{BaseURL: srv.URL})
	if got != nil || err != nil || calls != 0 {
		t.Errorf("without network = %v, %v after %d calls; want nil, nil and no call", got, err, calls)
	}

	got, err = refresh(sdk.RefreshModelsContext{AllowNetwork: true, BaseURL: srv.URL})
	if got != nil || err != nil {
		t.Errorf("only retired models = %v, %v; want nil, nil", got, err)
	}

	status = http.StatusUnauthorized

	_, err = refresh(sdk.RefreshModelsContext{AllowNetwork: true, BaseURL: srv.URL})
	if err == nil {
		t.Error("a 401 gave no error")
	}
}
