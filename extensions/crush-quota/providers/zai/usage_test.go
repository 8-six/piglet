package zai

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		labels []string
		err    error
	}{
		{
			name: "constructed fixture", body: string(providers.Fixture(t, "usage.json")),
			labels: []string{"5h", "Weekly", "Web / month"},
		},
		{
			name:   "unknown unit keeps the percentage",
			body:   `{"limits":[{"type":"TOKENS_LIMIT","unit":9,"percentage":5}]}`,
			labels: []string{"Tokens"},
		},
		{
			name: "malformed percentage",
			body: `{"data":{"limits":[{"type":"TOKENS_LIMIT","unit":3,"percentage":{}}]}}`, err: providers.ErrNoData,
		},
		{name: "no limits", body: `{"data":{"limits":[]}}`, err: providers.ErrNoData},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, err := Parse([]byte(tt.body), time.Unix(100, 0))
			if !errors.Is(err, tt.err) {
				t.Fatalf("error = %v", err)
			}

			if err == nil && !slices.Equal(providers.Labels(q), tt.labels) {
				t.Fatalf("labels = %v, want %v", providers.Labels(q), tt.labels)
			}
		})
	}
}

func TestParseNotJSON(t *testing.T) {
	_, err := Parse([]byte("nope"), time.Now())
	if err == nil {
		t.Fatal("no error for a page that is not JSON")
	}
}

func TestFixtureFigures(t *testing.T) {
	q, err := Parse(providers.Fixture(t, "usage.json"), time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}

	if want := []float64{12, 34, 25}; q.Plan != "pro" || !slices.Equal(providers.Used(q), want) {
		t.Errorf("plan %q, used %v, want %v", q.Plan, providers.Used(q), want)
	}

	if q.Windows[0].ResetsAt != 1800000000 || len(q.Analytics) != 1 || q.Analytics[0].Value != "250 of 1000" {
		t.Errorf("quota = %+v", q)
	}
}
