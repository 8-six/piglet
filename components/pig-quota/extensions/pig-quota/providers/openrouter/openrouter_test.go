package openrouter

import (
	"errors"
	"testing"
	"time"
)

func TestParse_ReadsTheWindows(t *testing.T) {
	t.Parallel()

	body := `{"data":{"limit":20,"usage":5,"usage_daily":1}}`

	q, err := Parse([]byte(body), time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}

	if q.Windows[0].Used != 25 || len(q.Analytics) != 1 {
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
