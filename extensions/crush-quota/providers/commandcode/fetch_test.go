package commandcode

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type requestTransport func(*http.Request) (*http.Response, error)

func (f requestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchRejectsUnsuccessfulResponse(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: requestTransport(func(r *http.Request) (*http.Response, error) {
		calls++

		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("request = %s, authorization = %q", r.Method, r.Header.Get("Authorization"))
		}

		return &http.Response{
			StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header),
		}, nil
	})}

	_, err := Fetch(context.Background(), client, "token")
	if err == nil || calls != 1 {
		t.Fatalf("Fetch error = %v, requests = %d", err, calls)
	}

	if errors.Is(err, context.Canceled) {
		t.Errorf("unexpected cancellation: %v", err)
	}
}
