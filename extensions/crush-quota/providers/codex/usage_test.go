package codex

import (
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

func testNow() time.Time { return time.Unix(1_796_536_000, 0) }

func fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile("testdata/" + name) //nolint:gosec // a fixture of this package
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func parsed(t *testing.T, name string) *providers.Quota {
	t.Helper()

	q, err := Parse(fixture(t, name), testNow())
	if err != nil {
		t.Fatal(err)
	}

	return q
}

func TestRecordedWindows(t *testing.T) {
	q := parsed(t, "usage.json")

	if q.Provider != Provider || q.Plan != "Plus" || q.UpdatedAt != testNow().Unix() {
		t.Errorf("header = %q %q %d", q.Provider, q.Plan, q.UpdatedAt)
	}

	want := []providers.Window{
		{ID: "primary", Label: "5h", Used: 23, ResetsAt: 1_796_551_675, Seconds: 18000},
		{ID: "secondary", Label: "Weekly", Used: 91.5, ResetsAt: 1_797_138_475, Seconds: 604800},
	}

	if !slices.Equal(q.Windows, want) {
		t.Errorf("windows = %+v, want %+v", q.Windows, want)
	}
}

func TestRecordedSectionsAndNothingInvented(t *testing.T) {
	q := parsed(t, "usage.json")

	if q.Credits == nil || q.Credits.Has || q.Credits.Balance != "0" {
		t.Errorf("credits = %+v", q.Credits)
	}

	if len(q.Models) != 1 || q.Models[0].Model != "gpt-6-astra" || q.Models[0].Status != "available" {
		t.Errorf("models = %+v", q.Models)
	}

	if q.Spend != nil || len(q.Analytics) != 0 || q.History != nil || q.Cache != nil {
		t.Errorf("figures the response lacks were invented: %+v", q)
	}
}

func TestExtendedAnalytics(t *testing.T) {
	want := map[string]string{
		"Requests": "blocked", "Local messages": "20 to 30", "Limit reached": "primary", "Limit resets": "2",
	}

	got := map[string]string{}
	for _, m := range parsed(t, "usage_extended.json").Analytics {
		got[m.Label] = m.Value
	}

	if !maps.Equal(got, want) {
		t.Errorf("analytics = %v, want %v", got, want)
	}
}

func TestParseToleratesChangedShapes(t *testing.T) {
	tests := []struct {
		name string
		body string
		ok   bool
	}{
		{"empty object", `{}`, false},
		{"not json", `nope`, false},
		{"no windows", `{"rate_limit":{"primary_window":null}}`, false},
		{"window only", `{"rate_limit":{"primary_window":{"used_percent":5}}}`, true},
		{"wrong types elsewhere", `{"rate_limit":{"primary_window":{"used_percent":5}},"credits":"x","model_usage":[1],` +
			`"additional_rate_limits":7,"spend_control":3,"plan_type":4}`, true},
		{"limits as a map", `{"rate_limit":{"primary_window":{"used_percent":5}},` +
			`"additional_rate_limits":{"m":{"primary_window":{"used_percent":9}}}}`, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, err := Parse([]byte(tt.body), testNow())
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v, want ok = %v", err, tt.ok)
			}

			if tt.ok && len(q.Windows) == 0 {
				t.Error("no windows")
			}
		})
	}
}
