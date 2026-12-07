package ollama

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		body string
		used []float64
		err  error
	}{
		{name: "constructed fixture", body: string(providers.Fixture(t, "usage.json")), used: []float64{37, 50}},
		{
			name: "malformed session", body: `{"limits":{"session":{"usage":"lots"},"weekly":{"usage":2}}}`,
			used: []float64{100},
		},
		{name: "no limits", body: `{"limits":[]}`, err: providers.ErrNoData},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, err := Parse([]byte(tt.body), time.Unix(100, 0))
			if !errors.Is(err, tt.err) {
				t.Fatalf("error = %v", err)
			}

			if err == nil && !slices.Equal(providers.Used(q), tt.used) {
				t.Fatalf("used = %v, want %v", providers.Used(q), tt.used)
			}
		})
	}
}

func TestParseCarriesNoReset(t *testing.T) {
	q, err := Parse(providers.Fixture(t, "usage.json"), time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}

	for _, w := range q.Windows {
		if w.ResetsAt != 0 {
			t.Errorf("window %s has a reset the endpoint did not give", w.Label)
		}
	}
}

func TestParseNotJSON(t *testing.T) {
	_, err := Parse([]byte("<html>"), time.Now())
	if err == nil {
		t.Fatal("no error for a page that is not JSON")
	}
}
