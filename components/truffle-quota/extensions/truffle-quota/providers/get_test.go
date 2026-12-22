package providers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// roundTrip answers every request with status and body.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func answer(status int, body string) *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		text := body
		if r.Header.Get("Authorization") != "Bearer t" {
			text = "no credential"
		}

		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(text))}, nil
	})}
}

func TestGet_ReturnsTheBodyOfA200Only(t *testing.T) {
	t.Parallel()

	body, err := Get(context.Background(), answer(http.StatusOK, "ok"), "https://example.test", Bearer("t"))
	if err != nil || string(body) != "ok" {
		t.Errorf("Get = %q, %v", body, err)
	}

	_, err = Get(context.Background(), answer(http.StatusFound, ""), "https://example.test", Bearer("t"))
	if !errors.Is(err, ErrStatus) {
		t.Errorf("a redirect: %v", err)
	}
}
