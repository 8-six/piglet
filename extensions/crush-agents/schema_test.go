package crushagents

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestReportJSONRoundTrip(t *testing.T) {
	want := Report{
		Mode: "plan", CycleKey: "ctrl+x", MaxConcurrent: 2,
		Modes: []ModeInfo{{Name: "plan"}}, Runs: []RunInfo{{ID: "one", Status: "running"}},
	}

	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}

	var got Report

	err = json.Unmarshal(data, &got)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip = %+v, want %+v", got, want)
	}
}
