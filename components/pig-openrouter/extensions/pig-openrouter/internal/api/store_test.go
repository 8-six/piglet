package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// watching returns a wait for n values read.
func watching(s *Store) (wait func(t *testing.T, n int)) {
	changes := make(chan struct{}, 16)

	s.Watch(func() { changes <- struct{}{} })

	return func(t *testing.T, n int) {
		t.Helper()

		for range n {
			select {
			case <-changes:
			case <-time.After(5 * time.Second):
				t.Fatal("the store read nothing")
			}
		}
	}
}

func TestStore_ReadsOnceWhileFresh(t *testing.T) {
	t.Parallel()

	var asked atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)

		_, _ = w.Write([]byte(`{"data":{"endpoints":[{"tag":"x"}]}}`))
	}))
	t.Cleanup(server.Close)

	s := &Store{Source: func() Client { return Client{Base: server.URL} }}
	wait := watching(s)

	s.ReadModel("a/b")
	s.ReadModel("a/b:nitro")
	wait(t, 1)
	s.ReadModel("a/b")

	if got := s.View("a/b"); len(got.Endpoints) != 1 || got.Reading || asked.Load() != 1 {
		t.Errorf("View() = %+v after %d requests", got, asked.Load())
	}

	s.ReadAccount()

	if asked.Load() != 1 {
		t.Error("the account was asked for without a key")
	}
}

func TestStore_ForgetsTheAccountOfAnotherKey(t *testing.T) {
	t.Parallel()

	client := serve(t, map[string]string{ //nolint:gosec // no key
		"/key": `{"data":{"label":"one"}}`, "/credits": `{"data":{}}`,
	})
	s := &Store{Source: func() Client { return client }}
	wait := watching(s)

	s.ReadAccount()
	wait(t, 2)

	if got := s.View(""); got.Key == nil || got.AccountAt.IsZero() {
		t.Fatalf("View() = %+v", got)
	}

	client.Key = ""

	s.ReadAccount()

	if got := s.View(""); got.Key != nil || got.Credits != nil {
		t.Error("the account of the last key is still there")
	}
}

func TestStore_KeepsALateAnswerFromTheNextKey(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		label := r.Header.Get("Authorization")
		if label == "Bearer old" {
			<-release
		}

		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"label": label}})
	}))
	t.Cleanup(server.Close)

	client := Client{Base: server.URL, Key: "old"}
	s := &Store{Source: func() Client { return client }}
	wait := watching(s)

	s.ReadAccount()

	client.Key = "new"

	s.ReadAccount()
	wait(t, 2)
	close(release)
	wait(t, 2)

	if got := s.View("").Key; got == nil || got.Label != "Bearer new" {
		t.Errorf("Key = %+v, want the new key's", got)
	}
}

func TestView_Country(t *testing.T) {
	t.Parallel()

	v := View{Providers: []Provider{
		{Slug: "a", Headquarters: "US", Datacenters: []string{"DE"}}, {Slug: "b", Headquarters: "SG"},
	}}
	if v.Country("a") != "DE" || v.Country("b") != "SG" || v.Country("c") != "" {
		t.Error("the country is not where the provider runs")
	}
}
