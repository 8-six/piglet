package pigopenrouter

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
)

func TestQuotaOf_AKeyWithoutLimitHasFigures(t *testing.T) {
	t.Parallel()

	got := quotaOf(&api.View{Key: &api.Key{UsageDaily: 1}, Credits: &api.Credits{Total: 5}})
	if len(got.Windows) != 0 || got.Credits.Balance != "$5.00" || len(got.Analytics) != 3 {
		t.Errorf("quotaOf() = %+v", got)
	}

	got = quotaOf(&api.View{Key: &api.Key{
		Limit: new(10.0), Remaining: new(4.0), Budget: &api.Budget{Scope: "workspace", Limit: 10, Remaining: 12},
	}})
	if len(got.Windows) != 2 || got.Windows[0].Used != 60 || got.Windows[1].Used != 0 {
		t.Errorf("windows = %+v", got.Windows)
	}
}
