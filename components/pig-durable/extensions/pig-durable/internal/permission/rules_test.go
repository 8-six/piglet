package permission

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestParseRules_DefaultsComeFirst(t *testing.T) {
	rules, err := parseRules(json.RawMessage(
		`{"bash":{"*":"ask","git *":{"action":"deny","reason":"no"}},"*":"allow","read":{"action":"deny"}}`))
	if err != nil {
		t.Fatal(err)
	}

	want := []Rule{
		{Tool: "*", Action: Allow},
		{Tool: "bash", Action: Ask},
		{Tool: "bash", Pattern: "git *", Action: Deny, Reason: "no"},
		{Tool: "read", Action: Deny},
	}
	if len(rules) != len(want) {
		t.Fatalf("rules = %+v", rules)
	}

	for i, r := range rules {
		if r != want[i] {
			t.Errorf("rule %d = %+v", i, r)
		}
	}
}

func TestParseRules_RejectsUnknownActions(t *testing.T) {
	for raw, want := range map[string]error{
		`{"a":"maybe"}`:       errUnknownAction,
		`{"a":{"x":"maybe"}}`: errUnknownAction,
		`[1]`:                 errPermissionAction,
	} {
		_, err := parseRules(json.RawMessage(raw))
		if !errors.Is(err, want) {
			t.Errorf("%s: %v", raw, err)
		}
	}

	rules, err := parseRules(json.RawMessage(" "))
	if rules != nil || err != nil {
		t.Errorf("empty = %v, %v", rules, err)
	}
}
