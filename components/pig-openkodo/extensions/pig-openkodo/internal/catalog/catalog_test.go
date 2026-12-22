package catalog

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

const publicCatalog = `{"models":[
	{"code":"claude-x","provider":"anthropic","context_window":1000000,"max_output":64000,
	 "capabilities":["vision"],"reasoning_efforts":["low","high"]},
	{"code":"gpt-x","provider":"openai","capabilities":{"reasoning":true}},
	{"code":"glm-x","provider":"zhipu","reasoning_efforts":["low"]},
	{"code":"video-x","kind":"video"},
	{"code":"soon-x","coming_soon":true}]}`

func server(t *testing.T, account string, status int) *httptest.Server {
	t.Helper()

	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := publicCatalog

		if r.URL.Path == "/v1/models" {
			if r.Header.Get("Authorization") != "Bearer ok_live_k" {
				t.Errorf("authorization = %q", r.Header.Get("Authorization"))
			}

			body = account
		} else if r.Header.Get("Authorization") != "" {
			t.Error("the public catalog got the key")
		}

		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)

	return s
}

func TestClient_ModelsRoutesByVendor(t *testing.T) {
	t.Parallel()

	s := server(t, "", http.StatusOK)

	models, err := Client{Root: s.URL + "/"}.Models(context.Background(), "")
	if err != nil || len(models) != 3 {
		t.Fatalf("models = %v, %v", models, err)
	}

	for i, want := range []struct{ api, base string }{
		{apiMessages, s.URL}, {apiResponses, s.URL + "/v1"}, {apiCompletions, s.URL + "/v1"},
	} {
		if models[i]["api"] != want.api || models[i]["baseUrl"] != want.base || models[i]["reasoning"] == any(false) {
			t.Errorf("model %d = %v", i, models[i])
		}
	}
}

func TestClient_ModelsKeepsOnlyWhatTheKeyMayCall(t *testing.T) {
	t.Parallel()

	s := server(t, `{"data":[{"id":"claude-x","provider":"openkodo","owned_by":"openkodo"}]}`, http.StatusOK)

	models, err := Client{Root: s.URL}.Models(context.Background(), "ok_live_k")
	if err != nil || len(models) != 1 || models[0]["api"] != apiMessages || models[0]["maxTokens"] != 64000 {
		t.Errorf("models = %v, %v", models, err)
	}
}

func TestClient_ModelsFailsWithoutACatalog(t *testing.T) {
	t.Parallel()

	s := server(t, "{}", http.StatusInternalServerError)

	_, err := Client{Root: s.URL}.Models(context.Background(), "ok_live_k")
	if !errors.Is(err, ErrNoModels) {
		t.Errorf("err = %v", err)
	}
}
