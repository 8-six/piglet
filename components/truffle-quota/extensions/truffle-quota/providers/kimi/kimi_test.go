package kimi

import (
	"errors"
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/truffle-quota/providers"
)

func TestParse_ReadsTheWindows(t *testing.T) {
	t.Parallel()

	body := `{"usage":{"limit":10,"used":1},"limits":[
		{"window":{"duration":5,"timeUnit":"TIME_UNIT_HOUR"},"detail":{"limit":4,"used":2}}]}`

	q, err := Parse([]byte(body), time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}

	if len(q.Windows) != 2 || q.Windows[0].Used != 50 || q.Windows[1].Used != 10 {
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
