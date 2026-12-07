package openrouter

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchRejectsRedirect(t *testing.T) {
	requests := 0
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		requests++

		return &http.Response{
			StatusCode: http.StatusFound, Header: http.Header{"Location": {"/target"}},
			Body: io.NopCloser(strings.NewReader("")), Request: r,
		}, nil
	})}

	_, err := Fetch(context.Background(), client, "test")
	if !errors.Is(err, ErrStatus) || requests != 1 {
		t.Fatalf("error = %v, requests = %d", err, requests)
	}
}
