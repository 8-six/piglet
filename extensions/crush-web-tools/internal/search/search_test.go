package search

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRunReadsEachBackendWithGET(t *testing.T) {
	tests := []struct {
		name, id, body string
	}{
		{name: "brave", id: Brave, body: `{"web":{"results":[{"title":"Go","url":"https://go.dev/","description":"lang"}]}}`},
		{name: "jina", id: Jina, body: `{"data":[{"title":"Go","url":"https://go.dev/","description":"lang"}]}`},
		{name: "searxng", id: SearXNG, body: `{"results":[{"title":"Go","url":"https://go.dev/","content":"lang"}]}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("method = %s, want GET", r.Method)
				}

				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			got, err := Run(context.Background(), srv.Client(), Backend{ID: tt.id, Key: "k", BaseURL: srv.URL},
				Query{Text: "go lang", Max: 5})
			if err != nil {
				t.Fatal(err)
			}

			if len(got) != 1 || got[0] != (Result{Title: "Go", URL: "https://go.dev/", Snippet: "lang"}) {
				t.Errorf("results = %+v", got)
			}
		})
	}
}

func TestRunNeedsAKey(t *testing.T) {
	_, err := Run(context.Background(), nil, Backend{ID: Brave}, Query{Text: "x"})
	if !errors.Is(err, ErrKey) {
		t.Errorf("err = %v, want ErrKey", err)
	}

	_, err = Run(context.Background(), nil, Backend{ID: "bing"}, Query{Text: "x"})
	if !errors.Is(err, ErrBackend) {
		t.Errorf("err = %v, want ErrBackend", err)
	}
}

func TestFilterKeepsAllowedAndDropsBlockedDomains(t *testing.T) {
	results := []Result{{URL: "https://go.dev/a"}, {URL: "https://pkg.go.dev/b"}, {URL: "https://example.com/"}}

	got := filter(append([]Result(nil), results...), Query{Allowed: []string{"go.dev"}, Blocked: []string{"pkg.go.dev"}})
	if len(got) != 1 || got[0].URL != "https://go.dev/a" {
		t.Errorf("filtered = %+v", got)
	}

	got = filter(append([]Result(nil), results...), Query{Max: 2})
	if len(got) != 2 {
		t.Errorf("max 2 kept %d", len(got))
	}
}

func TestWithSitesTurnsDomainFiltersIntoOperators(t *testing.T) {
	q := Query{Text: "go generics", Allowed: []string{"go.dev", "github.com"}, Blocked: []string{"spam.example"}}
	got := withSites(q)

	want := "go generics (site:go.dev OR site:github.com) -site:spam.example"
	if got != want {
		t.Errorf("withSites = %q, want %q", got, want)
	}

	if got := withSites(Query{Text: "plain"}); got != "plain" {
		t.Errorf("withSites without filters = %q", got)
	}
}
