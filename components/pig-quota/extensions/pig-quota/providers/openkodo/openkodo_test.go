package openkodo

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/pig-quota/providers"
)

func TestParse_ReadsWindowsCreditsAndRequests(t *testing.T) {
	t.Parallel()

	body := `{"plan":"Go","credits_remaining_micros":73400000,"credits_included_micros":100000000,
		"window_5h_used_pct":16.8,"credits_per_week_micros":50000000,"cost_7d_micros":18900000,
		"resets_5h_at":"2026-11-18T20:00:00Z","requests_5h":120,"requests_limit_5h":60000,"requests_7d":300}`

	q, err := Parse([]byte(body), time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}

	if q.Plan != "Go" || len(q.Windows) != 3 || q.Windows[0].Used != 16.8 || q.Windows[0].ResetsAt == 0 {
		t.Fatalf("quota = %+v", q)
	}

	if q.Credits == nil || q.Credits.Balance != "$73.40 of $100.00" || q.Analytics[0].Value != "120 of 60000" {
		t.Errorf("credits = %+v, analytics = %+v", q.Credits, q.Analytics)
	}
}

func TestParse_DerivesPercentagesFromAmounts(t *testing.T) {
	t.Parallel()

	body := `{"credits_per_week_micros":50000000,"cost_7d_micros":18900000,
		"credits_included_micros":100000000,"credits_remaining_micros":73400000}`

	q, err := Parse([]byte(body), time.Unix(1000, 0))
	if err != nil || len(q.Windows) != 2 {
		t.Fatalf("quota = %+v, %v", q, err)
	}

	for i, want := range []float64{37.8, 26.6} {
		if math.Abs(q.Windows[i].Used-want) > 0.01 {
			t.Errorf("window %d = %v, want %v", i, q.Windows[i].Used, want)
		}
	}
}

func TestParse_WantsAtLeastOneWindow(t *testing.T) {
	t.Parallel()

	_, err := Parse([]byte(`{"plan":"Go"}`), time.Unix(1000, 0))
	if !errors.Is(err, providers.ErrNoData) {
		t.Errorf("err = %v", err)
	}

	_, err = Parse([]byte(`nope`), time.Unix(1000, 0))
	if err == nil {
		t.Error("malformed input was accepted")
	}
}

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

func TestFetch_SendsTheKeyToOpenKodo(t *testing.T) {
	t.Parallel()

	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != Endpoint || r.Header.Get("Authorization") != "Bearer ok_live_x" {
			t.Errorf("request = %s %q", r.URL, r.Header.Get("Authorization"))
		}

		body := io.NopCloser(strings.NewReader(`{"window_7d_used_pct":1}`))

		return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
	})}

	q, err := Fetch(context.Background(), client, "ok_live_x")
	if err != nil || q.Provider != Provider {
		t.Errorf("quota = %+v, %v", q, err)
	}
}
