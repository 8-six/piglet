package api

import "testing"

func TestKeyInfo_ReadsAKeyWithoutLimit(t *testing.T) {
	t.Parallel()

	c := serve(t, map[string]string{ //nolint:gosec // no key
		"/key": `{"data":{"label":"sk-or-1","limit":null,"limit_remaining":null,"usage_daily":1.5,
			"data_policy":{"zdr_required":{"xai":true,"other":false}}}}`,
		"/credits": `{"data":{"total_credits":20,"total_usage":7.5}}`,
	})

	key, err := c.KeyInfo(t.Context())
	if err != nil || key.Limit != nil || key.UsageDaily != 1.5 {
		t.Fatalf("KeyInfo() = %+v, %v", key, err)
	}

	if !key.Policy.RequiresZDR("x-ai/grok") || key.Policy.RequiresZDR("deepseek/v3") {
		t.Error("the policy is not read by author")
	}

	credits, err := c.Credits(t.Context())
	if err != nil || credits.Left() != 12.5 {
		t.Errorf("Credits() = %+v, %v", credits, err)
	}
}
