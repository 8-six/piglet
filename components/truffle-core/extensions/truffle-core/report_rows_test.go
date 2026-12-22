package trufflecore

import (
	"strings"
	"testing"
	"time"
)

func TestContextRows_ShowsPlanUsageOnlyWithAQuota(t *testing.T) {
	t.Parallel()

	r := report{Model: "m", Provider: "p", Window: 100, Used: 50, Known: true, Now: time.Now()}
	without := strings.Join(contextRows(nil, r, 60), "\n")

	r.Quota = &quotaEntry{Windows: []quotaWindow{{Label: "Weekly", Used: 7}}}
	with := strings.Join(contextRows(nil, r, 60), "\n")

	if !strings.Contains(without, "p/m") || !strings.Contains(without, "(50%)") ||
		strings.Contains(without, "Plan usage") || !strings.Contains(with, "Weekly") {
		t.Errorf("rows = %s", with)
	}
}
