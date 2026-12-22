package commandcode

import (
	"errors"
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/truffle-quota/providers"
)

func TestParse_ReadsTheWindows(t *testing.T) {
	t.Parallel()

	body := `{"windowLimits":{"weekly":{"cap":10,"used":5}},"credits":{"monthlyCredits":2}}`

	q, err := Parse([]byte(body), nil, time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}

	if len(q.Windows) != 1 || q.Windows[0].Used != 50 || q.Credits.Balance != "2.00" {
		t.Errorf("quota = %+v", q)
	}
}

func TestParse_WantsAtLeastOneWindow(t *testing.T) {
	t.Parallel()

	_, err := Parse([]byte(`{}`), nil, time.Unix(1000, 0))
	if !errors.Is(err, providers.ErrNoData) {
		t.Errorf("err = %v", err)
	}
}
