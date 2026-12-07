package crushclaudeagent

import (
	"encoding/json"
	"testing"
)

// The field names are the contract of docs/quota.md; the reader in the frontend and the publisher in the crush
// extension's quota package use the same.
func TestQuotaWireNamesMatchTheContract(t *testing.T) {
	q := Quota{
		Provider: "claude-bridge", Plan: "Max", UpdatedAt: 100,
		Windows: []Window{{ID: "five_hour", Label: "5h", Used: 6, ResetsAt: 200, Seconds: 18000}},
		Models:  []ModelLimit{{Model: "Opus", Windows: []Window{{Label: "Weekly", Used: 12}}}},
	}

	data, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}

	want := `{"provider":"claude-bridge","plan":"Max","updatedAt":100,` +
		`"windows":[{"id":"five_hour","label":"5h","used":6,"resetsAt":200,"seconds":18000}],` +
		`"models":[{"model":"Opus","windows":[{"label":"Weekly","used":12}]}]}`
	if string(data) != want {
		t.Errorf("wire form\n got %s\nwant %s", data, want)
	}
}

func TestChannelsKeepTheirWireNames(t *testing.T) {
	for got, want := range map[string]string{
		QuotaChannel:     "pig-crush:quota",
		SettingsChannel:  "pig-crush:settings",
		SettingsRequest:  "pig-crush:settings:request",
		RateLimitChannel: "claude-bridge:rate-limit",
	} {
		if got != want {
			t.Errorf("channel %q, want %q", got, want)
		}
	}
}

func TestSettingsPageWireNames(t *testing.T) {
	page := Tab{ID: "x", Title: "T", Order: 1, File: "/f", Groups: []TabGroup{{Title: "G", Fields: []TabField{
		{Key: "k", Label: "L", Help: "H", Type: "int", Min: 1, Max: 2, Step: 1, Default: 1},
	}}}}

	data, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}

	want := `{"id":"x","title":"T","order":1,"file":"/f","groups":[{"title":"G","fields":` +
		`[{"key":"k","label":"L","help":"H","type":"int","min":1,"max":2,"step":1,"default":1}]}]}`
	if string(data) != want {
		t.Errorf("wire form\n got %s\nwant %s", data, want)
	}
}
