package prune

import (
	"testing"
	"time"
)

func TestCacheLine(t *testing.T) {
	now := time.UnixMilli(1_000_000)
	at := func(ago time.Duration) int64 { return now.Add(-ago).UnixMilli() }

	tests := []struct {
		name string
		data Data
		want string
	}{
		{"no response", Data{Cache: Cache{State: "unknown"}}, "unknown"},
		{
			"warm with a lifetime",
			Data{Cache: Cache{State: "warm", LastResponseAt: at(130 * time.Second)}, Profile: Profile{TTLSeconds: 300}},
			"warm · 2m 10s old · 2m 50s left",
		},
		{
			"warm past its lifetime is cold",
			Data{Cache: Cache{State: "warm", LastResponseAt: at(400 * time.Second)}, Profile: Profile{TTLSeconds: 300}},
			"cold · 6m 40s old",
		},
		{"no lifetime", Data{Cache: Cache{State: "cold", LastResponseAt: at(5 * time.Second)}}, "cold · 5s old"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.data.CacheLine(now); got != tt.want {
				t.Errorf("CacheLine = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDuration(t *testing.T) {
	tests := map[time.Duration]string{
		42 * time.Second: "42s", 65 * time.Second: "1m 05s", 3720 * time.Second: "1h 02m",
	}

	for d, want := range tests {
		if got := Duration(d); got != want {
			t.Errorf("Duration(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestAgeIsUnknownWithoutAResponse(t *testing.T) {
	now := time.UnixMilli(5_000_000)

	if _, ok := (Data{}).Age(now); ok {
		t.Error("Age reports a value without a response")
	}

	age, ok := Data{Cache: Cache{LastResponseAt: now.Add(-3 * time.Second).UnixMilli()}}.Age(now)
	if !ok || age != 3*time.Second {
		t.Errorf("Age = %v, %v, want 3s", age, ok)
	}
}
