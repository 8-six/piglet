package codex

import (
	"encoding/json"
	"testing"
)

func TestAdditional_ReadsAListAndAMap(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{`[{"limit_name":"x","rate_limit":{}}]`, `{"x":{}}`} {
		if got := additional(json.RawMessage(raw)); len(got) != 1 || got[0].name != "x" {
			t.Errorf("additional(%s) = %+v", raw, got)
		}
	}
}
