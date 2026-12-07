package grok

import (
	"errors"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

func TestFixtureWindow(t *testing.T) {
	q, err := Parse(providers.Fixture(t, "usage.json"), time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}

	w := q.Windows[0]
	if w.Label != "Week (credits)" || w.Used != 42 || w.Seconds != providers.Week || w.ResetsAt == 0 {
		t.Errorf("window = %+v", w)
	}
}

func TestFixtureProductsAndSpend(t *testing.T) {
	q, err := Parse(providers.Fixture(t, "usage.json"), time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}

	if len(q.Models) != 1 || q.Models[0].Model != "Build" || q.Models[0].Windows[0].Used != 30 {
		t.Errorf("models = %+v", q.Models)
	}

	if q.Spend == nil || *q.Spend.Used != 1250 || *q.Spend.Limit != 5000 || q.Spend.Reached {
		t.Errorf("spend = %+v", q.Spend)
	}
}

func TestParseTolerates(t *testing.T) {
	tests := []struct {
		name string
		body string
		err  error
	}{
		{name: "omitted percent is zero", body: `{"config":{"billingPeriodStart":1800000000,"billingPeriodEnd":1800600000}}`},
		{
			name: "malformed percent is zero",
			body: `{"config":{"billingPeriodStart":1800000000,"billingPeriodEnd":1800600000,"creditUsagePercent":"x"}}`,
		},
		{name: "no period", body: `{"config":{"creditUsagePercent":5}}`, err: providers.ErrNoData},
		{
			name: "backwards period", body: `{"config":{"billingPeriodStart":1800600000,"billingPeriodEnd":1800000000}}`,
			err: providers.ErrNoData,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, err := Parse([]byte(tt.body), time.Now())
			if !errors.Is(err, tt.err) {
				t.Fatalf("error = %v", err)
			}

			if err == nil && (q.Windows[0].Used != 0 || q.Windows[0].Label != "Month (credits)") {
				t.Fatalf("window = %+v", q.Windows[0])
			}
		})
	}
}
