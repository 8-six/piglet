package codex

import (
	"errors"
	"testing"
	"time"
)

func TestParse_ReadsWindowsCreditsAndModels(t *testing.T) {
	t.Parallel()

	body := `{"plan_type":"plus","rate_limit":{"primary_window":{"used_percent":30,"limit_window_seconds":18000}},
		"credits":{"has_credits":true,"balance":"9"},"code_review_rate_limit":{"secondary_window":{"used_percent":1}}}`

	q, err := Parse([]byte(body), time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}

	if q.Plan != "Plus" || len(q.Windows) != 1 || q.Windows[0].Label != "5h" || q.Credits.Balance != "9" ||
		len(q.Models) != 1 {
		t.Errorf("quota = %+v", q)
	}

	_, err = Parse([]byte(`{}`), time.Unix(0, 0))
	if !errors.Is(err, ErrNoData) {
		t.Errorf("err = %v", err)
	}
}
