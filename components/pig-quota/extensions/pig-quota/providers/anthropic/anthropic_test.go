package anthropic

import (
	"errors"
	"testing"
	"time"
)

func TestParse_ReadsTheWindows(t *testing.T) {
	t.Parallel()

	body := `{"five_hour":{"utilization":40},"seven_day_opus":{"utilization":5},"extra_usage":{"used_credits":250}}`

	q, err := Parse([]byte(body), time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}

	if len(q.Windows) != 1 || q.Windows[0].Used != 40 || len(q.Models) != 1 || *q.Spend.Used != 2.5 {
		t.Errorf("quota = %+v", q)
	}
}

func TestParse_WantsAtLeastOneWindow(t *testing.T) {
	t.Parallel()

	_, err := Parse([]byte(`{}`), time.Unix(1000, 0))
	if !errors.Is(err, ErrNoData) {
		t.Errorf("err = %v", err)
	}
}
