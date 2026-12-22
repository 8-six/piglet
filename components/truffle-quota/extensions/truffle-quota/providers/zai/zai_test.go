package zai

import (
	"errors"
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/truffle-quota/providers"
)

func TestParse_ReadsTheWindows(t *testing.T) {
	t.Parallel()

	body := `{"data":{"level":"pro","limits":[
		{"type":"TOKENS_LIMIT","percentage":8,"unit":3,"number":5},
		{"type":"TIME_LIMIT","usage":100,"currentValue":10}]}}`

	q, err := Parse([]byte(body), time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}

	if q.Plan != "pro" || len(q.Windows) != 2 || q.Windows[0].Label != "5h" || q.Windows[1].Used != 10 {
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
