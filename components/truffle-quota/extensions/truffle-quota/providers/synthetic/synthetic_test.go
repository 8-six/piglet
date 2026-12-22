package synthetic

import (
	"errors"
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/truffle-quota/providers"
)

func TestParse_ReadsTheWindows(t *testing.T) {
	t.Parallel()

	body := `{"weeklyTokenLimit":{"percentRemaining":75,"maxCredits":"$10","remainingCredits":"$4"}}`

	q, err := Parse([]byte(body), time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}

	if len(q.Windows) != 1 || q.Windows[0].Used != 25 || *q.Spend.Used != 6 || q.Spend.Currency != "USD" {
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
