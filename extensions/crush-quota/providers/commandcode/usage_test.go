package commandcode

import (
	"errors"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

func TestFixtureWindows(t *testing.T) {
	q, err := Parse(providers.Fixture(t, "credits.json"), providers.Fixture(t, "summary.json"), time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}

	first := q.Windows[0]
	if len(q.Windows) != 2 || first.Label != "5h" || first.Used != 25 || first.ResetsAt != 1799748000 {
		t.Fatalf("windows = %+v", q.Windows)
	}

	if monthly := q.Windows[1]; monthly.Label != "Monthly" || monthly.Used != 35 || monthly.ResetsAt != 0 {
		t.Errorf("monthly = %+v", monthly)
	}
}

func TestFixtureCredits(t *testing.T) {
	q, err := Parse(providers.Fixture(t, "credits.json"), nil, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}

	if q.Credits == nil || !q.Credits.Has || q.Credits.Balance != "16.75" {
		t.Errorf("credits = %+v", q.Credits)
	}
}

func TestParseTolerates(t *testing.T) {
	fixture := string(providers.Fixture(t, "credits.json"))
	tests := []struct {
		name    string
		body    string
		summary string
		windows int
		err     error
	}{
		{name: "no summary", body: fixture, windows: 1},
		{name: "broken summary", body: fixture, summary: `{"totalMonthlyCredits":"x"}`, windows: 1},
		{
			name: "summary only", body: `{"credits":{"monthlyCredits":5}}`, summary: `{"totalMonthlyCredits":5}`,
			windows: 1,
		},
		{name: "no window", body: `{"credits":{"monthlyCredits":5}}`, err: providers.ErrNoData},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, err := Parse([]byte(tt.body), []byte(tt.summary), time.Now())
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
	_, err := Parse([]byte("<html>"), nil, time.Now())
	if err == nil {
		t.Fatal("no error for a page that is not JSON")
	}
}
