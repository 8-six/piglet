package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// serve answers each path with a body, and 404 for any other.
func serve(t *testing.T, bodies map[string]string) Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := bodies[r.URL.RequestURI()]
		if !ok || r.Header.Get("Authorization") != "Bearer secret" {
			http.NotFound(w, r)

			return
		}

		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	return Client{Base: server.URL, Key: "secret"}
}

func TestGeneration_ReadsWhoAnswered(t *testing.T) {
	t.Parallel()

	c := serve(t, map[string]string{"/generation?id=gen-1%262": `{"data":{"provider_name":"Groq","total_cost":0.5,
		"provider_responses":[{"provider_name":"Other","status":502},{"provider_name":"Groq","status":200}]}}`})

	got, err := c.Generation(t.Context(), "gen-1&2")
	if err != nil || got.Provider != "Groq" || got.Cost != 0.5 || len(got.Responses) != 2 {
		t.Fatalf("Generation() = %+v, %v", got, err)
	}

	_, err = c.Generation(t.Context(), "gen-2")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown reply gives %v", err)
	}
}

func TestGet_NeverFollowsARedirect(t *testing.T) {
	t.Parallel()

	reached := false

	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer other.Close()

	server := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer server.Close()

	_, err := Client{Base: server.URL, Key: "secret"}.KeyInfo(t.Context())
	if !errors.Is(err, ErrStatus) || reached {
		t.Errorf("err = %v, other host reached = %v", err, reached)
	}
}

func TestCheckStatus(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]error{
		http.StatusOK: nil, http.StatusUnauthorized: ErrDenied, http.StatusForbidden: ErrDenied,
		http.StatusNotFound: ErrNotFound, http.StatusBadGateway: ErrStatus,
	} {
		got := checkStatus(status)
		if !errors.Is(got, want) {
			t.Errorf("checkStatus(%d) = %v, want %v", status, got, want)
		}
	}
}
