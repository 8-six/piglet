package synthetic

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

func TestFixtureWindows(t *testing.T) {
	q, err := Parse(providers.Fixture(t, "usage.json"), time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]float64{"Credits / week": 25, "Requests / 5h": 100.0 * 15 / 135, "Search / hour": 20}
	if len(q.Windows) != len(want) {
		t.Fatalf("windows = %+v", q.Windows)
	}

	for _, w := range q.Windows {
		if got, ok := want[w.Label]; !ok || math.Abs(w.Used-got) > 0.001 {
			t.Errorf("window %s = %v", w.Label, w.Used)
		}
	}
}

func TestFixtureSpendAndAnalytics(t *testing.T) {
	q, err := Parse(providers.Fixture(t, "usage.json"), time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}

	spend := q.Spend
	if spend == nil || *spend.Used != 6 || *spend.Limit != 24 || spend.Currency != "USD" || spend.Period != "week" {
		t.Errorf("spend = %+v", spend)
	}

	if len(q.Analytics) != 1 || q.Analytics[0].Value != "+0.48 credits" {
		t.Errorf("analytics = %+v", q.Analytics)
	}
}

func TestParseTolerates(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		windows int
		err     error
	}{
		{
			name: "malformed credit field",
			body: `{"weeklyTokenLimit":{"percentRemaining":"most"},"rollingFiveHourLimit":{"max":10,"remaining":4}}`, windows: 1,
		},
		{name: "empty", body: `{}`, err: providers.ErrNoData},
		{name: "zero max", body: `{"rollingFiveHourLimit":{"max":0,"remaining":0}}`, err: providers.ErrNoData},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, err := Parse([]byte(tt.body), time.Now())
			if !errors.Is(err, tt.err) {
				t.Fatalf("error = %v", err)
			}

			if err == nil && len(q.Windows) != tt.windows {
				t.Fatalf("windows = %+v", q.Windows)
			}
		})
	}
}

func TestParseNotJSON(t *testing.T) {
	_, err := Parse([]byte("<html>"), time.Now())
	if err == nil {
		t.Fatal("no error for a page that is not JSON")
	}
}
