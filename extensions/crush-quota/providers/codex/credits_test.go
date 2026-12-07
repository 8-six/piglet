package codex

import (
	"testing"
)

func TestExtendedCreditsAndSpend(t *testing.T) {
	q := parsed(t, "usage_extended.json")

	if len(q.Windows) != 1 || q.Windows[0].ResetsAt != testNow().Unix()+600 {
		t.Errorf("relative reset not used: %+v", q.Windows)
	}

	if q.Credits == nil || !q.Credits.Has || q.Credits.Balance != "12.5" {
		t.Errorf("credits = %+v", q.Credits)
	}

	if q.Spend == nil || !q.Spend.Reached || q.Spend.Limit == nil || *q.Spend.Limit != 50 {
		t.Errorf("spend = %+v", q.Spend)
	}
}
