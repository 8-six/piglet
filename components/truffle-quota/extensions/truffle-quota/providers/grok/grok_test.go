package grok

import (
	"errors"
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/truffle-quota/providers"
)

func TestParse_ReadsTheWindows(t *testing.T) {
	t.Parallel()

	body := `{"config":{"currentPeriod":{"start":1000,"end":2000},"creditUsagePercent":30}}`

	q, err := Parse([]byte(body), time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}

	if len(q.Windows) != 1 || q.Windows[0].Used != 30 || q.Windows[0].Seconds != 1000 {
		t.Errorf("quota = %+v", q)
	}
}

func TestParse_WantsAtLeastOneWindow(t *testing.T) {
	t.Parallel()

	_, err := Parse([]byte(`{}`), time.Unix(1000, 0))
	if !errors.Is(err, providers.ErrNoData) {
		t.Errorf("err = %v", err)
	}
}
