package opencodego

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
			name: "constructed fixture drops the out of range month", body: string(providers.Fixture(t, "usage.json")),
			labels: []string{"5h", "Weekly"},
		},
		{name: "top level object", body: `{"monthly":{"percent":3}}`, labels: []string{"Monthly"}},
		{name: "malformed percent", body: `{"usage":{"rolling":{"percent":{}}}}`, err: providers.ErrNoData},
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
	_, err := Parse([]byte("<html>"), time.Now())
	if err == nil {
		t.Fatal("no error for a page that is not JSON")
	}
}

func TestFixtureFigures(t *testing.T) {
	q, err := Parse(providers.Fixture(t, "usage.json"), time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}

	if want := []float64{12.5, 40}; !slices.Equal(providers.Used(q), want) {
		t.Errorf("used = %v, want %v", providers.Used(q), want)
	}

	if q.Windows[0].ResetsAt != 1799748000 || q.Windows[1].ResetsAt != 1800500000 {
		t.Errorf("windows = %+v", q.Windows)
	}
}
