package codex

import (
	"testing"
)

func TestRateLimit_SaysWhenRequestsAreBlocked(t *testing.T) {
	t.Parallel()

	allowed := false

	for want, limit := range map[string]rateLimit{"blocked": {Allowed: &allowed}, "limit reached": {Reached: true}} {
		if got := limit.metrics(); len(got) != 1 || got[0].Value != want {
			t.Errorf("metrics = %+v, want %q", got, want)
		}
	}
}
