package codex

import (
	"encoding/json"
	"testing"
)

func TestSpend_NeedsALimitOrAReachedMark(t *testing.T) {
	t.Parallel()

	if got := spend(json.RawMessage(`{}`)); got != nil {
		t.Errorf("spend = %+v", got)
	}

	got := spend(json.RawMessage(`{"reached":true,"individual_limit":5}`))
	if got == nil || !got.Reached || *got.Limit != 5 {
		t.Errorf("spend = %+v", got)
	}
}

func TestCredits_ShowsARange(t *testing.T) {
	t.Parallel()

	_, metrics := credits(json.RawMessage(`{"approx_local_messages":[20,30]}`), nil)
	if len(metrics) != 1 || metrics[0].Value != "20 to 30" {
		t.Errorf("metrics = %+v", metrics)
	}
}
