package anthropic

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestConstructedUsage(t *testing.T) {
	fixture, err := os.ReadFile("testdata/usage.json")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		body []byte
		want bool
	}{
		{"constructed", fixture, true}, {"malformed", []byte(`{"data":"bad","five_hour":{"utilization":"bad"}}`), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			q, err := Parse(tc.body, time.Unix(100, 0))
			if (err == nil) != tc.want {
				t.Fatalf("Parse: %v", err)
			}

			if tc.want && (q.Provider != Provider || len(q.Windows) == 0) {
				t.Fatalf("quota = %+v", q)
			}
		})
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestFetchRejectsRedirect(t *testing.T) {
	requests := 0
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		requests++

		return &http.Response{
			StatusCode: http.StatusFound, Header: http.Header{"Location": {"/other"}},
			Body: io.NopCloser(strings.NewReader("")), Request: r,
		}, nil
	})}

	_, err := Fetch(context.Background(), client, "test")
	if err == nil || requests != 1 {
		t.Fatalf("redirect: %v, requests %d", err, requests)
	}
}
