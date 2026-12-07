package crushquota

import (
	"testing"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

func TestRepublishDoesNotEndRunningFetch(t *testing.T) {
	f := quotaFetch{ext: sdk.New("test"), pending: &providers.Quota{Provider: "p"}}

	now := time.Now()
	if !f.schedule.Begin(now, time.Minute) {
		t.Fatal("fetch did not start")
	}

	f.republish()

	if f.schedule.Begin(now.Add(time.Hour), time.Minute) {
		t.Fatal("republishing allowed a concurrent fetch")
	}

	f.finish(nil)

	if !f.schedule.Begin(now.Add(time.Hour), time.Minute) {
		t.Fatal("finished fetch remains busy")
	}
}
