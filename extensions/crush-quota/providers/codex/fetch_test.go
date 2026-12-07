package codex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFetchIsAGetWithTheLoginHeaders(t *testing.T) {
	var method, auth string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, auth = r.Method, r.Header.Get("Authorization")

		_, _ = w.Write(fixture(t, "usage.json"))
	}))
	defer server.Close()

	client := server.Client()
	client.Transport = rewrite{server.URL, client.Transport}

	q, err := Fetch(context.Background(), client, "tok")
	if err != nil || q == nil {
		t.Fatalf("Fetch = %v, %v", q, err)
	}

	if method != http.MethodGet || auth != "Bearer tok" {
		t.Errorf("request = %s with %q", method, auth)
	}
}

func TestFetchRefusedStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	client := server.Client()
	client.Transport = rewrite{server.URL, client.Transport}

	_, err := Fetch(context.Background(), client, "tok")
	if err == nil {
		t.Error("a 401 gave data")
	}
}

// rewrite sends every request to the test server, whatever its URL.
type rewrite struct {
	target string
	next   http.RoundTripper
}

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme, clone.URL.Host = "http", r.target[len("http://"):]

	return r.next.RoundTrip(clone)
}

func TestFetchRejectsRedirect(t *testing.T) {
	requests := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++

		http.Redirect(w, r, "/other", http.StatusFound)
	}))
	defer server.Close()

	client := server.Client()
	client.Transport = rewrite{server.URL, client.Transport}
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return nil }

	_, err := Fetch(context.Background(), client, "tok")
	if err == nil || requests != 1 {
		t.Errorf("redirect: err = %v, requests = %d", err, requests)
	}
}

func TestFetchRelativeResetAfterResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(1100 * time.Millisecond)

		_, _ = w.Write([]byte(`{"rate_limit":{"primary_window":{"used_percent":0,"reset_after_seconds":60}}}`))
	}))
	defer server.Close()

	client := server.Client()
	client.Transport = rewrite{server.URL, client.Transport}

	q, err := Fetch(context.Background(), client, "tok")
	if err != nil {
		t.Fatal(err)
	}

	if q.Windows[0].ResetsAt < time.Now().Unix()+59 {
		t.Errorf("reset = %d", q.Windows[0].ResetsAt)
	}
}
