package providers

import (
	"encoding/json"
	"testing"
)

func TestNumber(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want float64
		ok   bool
	}{
		{"number", `12.5`, 12.5, true},
		{"numeric string", `" 7 "`, 7, true},
		{"word", `"bad"`, 0, false},
		{"object", `{}`, 0, false},
		{"null", `null`, 0, false},
		{"missing", ``, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Number(json.RawMessage(tt.raw))
			if got != tt.want || ok != tt.ok {
				t.Errorf("Number(%s) = %v, %v", tt.raw, got, ok)
			}
		})
	}
}

func TestTime(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want int64
	}{
		{"seconds", `1800000000`, 1800000000},
		{"milliseconds", `1800000000000`, 1800000000},
		{"rfc3339", `"2027-01-15T08:00:00Z"`, 1800000000},
		{"garbage", `"soon"`, 0},
		{"negative", `-5`, 0},
		{"object", `{}`, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Time(json.RawMessage(tt.raw)); got != tt.want {
				t.Errorf("Time(%s) = %d, want %d", tt.raw, got, tt.want)
			}
		})
	}
}

func TestObjectAndList(t *testing.T) {
	if Object(json.RawMessage(`[1]`)) != nil || Object(json.RawMessage(`{"a":1}`))["a"] == nil {
		t.Error("Object")
	}

	if List(json.RawMessage(`{}`)) != nil || len(List(json.RawMessage(`[1,2]`))) != 2 {
		t.Error("List")
	}
}
