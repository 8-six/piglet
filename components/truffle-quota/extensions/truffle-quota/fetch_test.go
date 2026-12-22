package trufflequota

import (
	"context"
	"net/http"
	"testing"

	"github.com/8-six/truffle/extensions/truffle-quota/providers"
)

func TestQuotaFetch_RunKeepsNothingOfAFailure(t *testing.T) {
	t.Parallel()

	f := &quotaFetch{src: source{fetch: func(context.Context, *http.Client, string) (*providers.Quota, error) {
		return nil, providers.ErrNoData
	}}}
	f.run("token")

	if f.pending != nil || f.schedule.busy {
		t.Errorf("fetch = %+v", f)
	}
}
