package pigquota

import (
	"strings"
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/pig-quota/providers"
)

func TestReportRows_ListsEverySection(t *testing.T) {
	t.Parallel()

	now := time.Unix(1000, 0)
	quota := providers.Quota{
		Provider: "openkodo", Plan: "Go",
		Windows:   []providers.Window{{Label: "5 hours", Used: 12, ResetsAt: 4600}},
		Credits:   &providers.Credits{Balance: "$1.00"},
		Models:    []providers.ModelLimit{{Model: "m", Windows: []providers.Window{{Label: "7 days", Used: 3}}}},
		Analytics: []providers.Metric{{Label: "Requests", Value: "4"}},
	}

	got := strings.Join(reportRows(nil, []providers.Quota{quota, quota}, now, 66), "\n")
	for _, want := range []string{"openkodo · Go", "5 hours", "12%", "$1.00", "m 7 days", "Requests"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing:\n%s", want, got)
		}
	}

	if empty := reportRows(nil, nil, now, 66); len(empty) != 1 || empty[0] != noData {
		t.Errorf("empty = %q", empty)
	}
}
