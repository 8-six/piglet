package openrouter

import (
	"os"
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
