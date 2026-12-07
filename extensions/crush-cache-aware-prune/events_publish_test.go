package crushcacheawareprune

import (
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

func TestReportOfCarriesFigures(t *testing.T) {
	f := engine.Figures{
		Enabled: true, ProfileName: "model", TTL: time.Hour, PendingTokens: 123,
		Requests: 4, CapEnabled: true, CompressResults: 2,
	}

	r := reportOf(f, nil)

	if !r.Enabled || r.Profile.Name != "model" || r.Profile.TTLSeconds != 3600 || r.Pending.Tokens != 123 ||
		r.Requests != 4 || !r.Cap.Enabled || r.Compress.Results != 2 {
		t.Fatalf("report %+v", r)
	}
}
