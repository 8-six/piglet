package providers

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

func reply(r *http.Request, status int, body string, header http.Header) (*http.Response, error) {
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func TestGet(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		location   string
		wantErr    error
		wantLen    int
		wantAccept string
	}{
		{name: "ok", status: http.StatusOK, body: `{"a":1}`, wantLen: 7},
		{name: "server error", status: http.StatusInternalServerError, wantErr: ErrStatus},
		{name: "redirect is rejected", status: http.StatusFound, location: "/other", wantErr: ErrStatus},
		{name: "body is limited", status: http.StatusOK, body: strings.Repeat("x", maxBody+10), wantLen: maxBody},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests := 0
			client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				requests++

				if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer tok" {
					t.Errorf("request = %s, auth %q", r.Method, r.Header.Get("Authorization"))
				}

				return reply(r, tt.status, tt.body, http.Header{"Location": {tt.location}})
			})}

			body, err := Get(context.Background(), client, "https://example.test/usage", Bearer("tok"))
			if !errors.Is(err, tt.wantErr) || len(body) != tt.wantLen || requests != 1 {
				t.Fatalf("len %d, error %v, requests %d", len(body), err, requests)
			}
		})
	}
}
