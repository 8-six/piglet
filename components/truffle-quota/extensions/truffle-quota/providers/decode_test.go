package providers

import (
	"encoding/json"
	"testing"
)

func TestNumber_ReadsNumbersAndNumericText(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]float64{`1.5`: 1.5, `" 12 "`: 12} {
		if got, ok := Number(json.RawMessage(raw)); !ok || got != want {
			t.Errorf("Number(%s) = %v %v", raw, got, ok)
		}
	}

	for _, raw := range []string{`null`, `"NaN"`, `{}`} {
		if _, ok := Number(json.RawMessage(raw)); ok {
			t.Errorf("Number(%s) must fail", raw)
		}
	}
}

func TestTime_AcceptsSecondsMillisecondsAndRFC3339(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{`1700000000`, `1700000000000`, `"2023-11-14T22:13:20Z"`} {
		if got := Time(json.RawMessage(raw)); got != 1700000000 {
			t.Errorf("Time(%s) = %d", raw, got)
		}
	}

	if Object(json.RawMessage(`[]`)) != nil || List(json.RawMessage(`{}`)) != nil || Text(json.RawMessage(`1`)) != "" {
		t.Error("another type must read as empty")
	}
}
