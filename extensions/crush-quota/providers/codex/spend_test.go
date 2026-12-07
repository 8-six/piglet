package codex

import (
	"encoding/json"
	"testing"
)

func TestSpendRequiresAReportedFigure(t *testing.T) {
	if got := spend(json.RawMessage(`{}`)); got != nil {
		t.Errorf("empty spend = %+v", got)
	}

	got := spend(json.RawMessage(`{"individual_limit":50}`))
	if got == nil || got.Limit == nil || *got.Limit != 50 {
		t.Errorf("spend = %+v", got)
	}
}
