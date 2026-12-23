package routing

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
)

func endpoints() []api.Endpoint {
	tools := []string{"tools"}

	return []api.Endpoint{
		{Tag: "a", ModelID: "m", Parameters: tools, Quantization: "fp4", Price: api.Price{Prompt: "0.000001"}},
		{Tag: "b/turbo", ModelID: "m", Parameters: tools, Quantization: "fp8", Price: api.Price{Prompt: "0.000003"}},
		{Tag: "c", ModelID: "m"},
	}
}

func TestRoutes_SaysWhyEachIsLeftOut(t *testing.T) {
	t.Parallel()

	zdr := api.ZDR{"m a": true}

	for name, tc := range map[string]struct {
		rule Rule
		zdr  api.ZDR
		tag  string
		want string
	}{
		"nothing":            {Rule{}, zdr, "a", ""},
		"tools":              {Rule{}, zdr, "c", OutTools},
		"blocked":            {Rule{Ignore: []string{"b"}}, zdr, "b/turbo", OutBlocked},
		"only":               {Rule{Only: []string{"a"}}, zdr, "b/turbo", OutNotAllowed},
		"no fallback":        {Rule{Order: []string{"a"}, AllowFallbacks: new(false)}, zdr, "b/turbo", OutNotPreferred},
		"retention":          {Rule{ZDR: new(true)}, zdr, "b/turbo", OutRetention},
		"retention not read": {Rule{ZDR: new(true)}, nil, "b/turbo", ""},
		"price":              {Rule{MaxPrice: &MaxPrice{Prompt: new(2.0)}}, zdr, "b/turbo", OutPrice},
		"quantization":       {Rule{Quantizations: []string{"fp8"}}, zdr, "a", OutQuantization},
	} {
		for _, r := range Routes(&tc.rule, endpoints(), tc.zdr) {
			if r.Tag == tc.tag && r.Out != tc.want {
				t.Errorf("%s: %s is out for %q, want %q", name, r.Tag, r.Out, tc.want)
			}
		}
	}
}

func TestTakes_FamiliesAsOpenRouterDoes(t *testing.T) {
	t.Parallel()

	rule := Rule{Quantizations: []string{"fp4", "mxfp8", "unknown"}}
	for q, want := range map[string]bool{
		"fp4": true, "nvfp4": true, "mxfp4": true, "mxfp8": true, "fp8": false, "": true,
	} {
		if got := rule.takes(q); got != want {
			t.Errorf("takes(%q) = %v", q, got)
		}
	}
}

func TestRoutes_PutsThePreferredFirst(t *testing.T) {
	t.Parallel()

	got := Routes(&Rule{Order: []string{"b"}}, endpoints(), nil)
	if got[0].Tag != "b/turbo" || got[0].Place != 1 || got[2].Tag != "c" || len(Open(got)) != 2 {
		t.Errorf("Routes() = %+v", got)
	}
}

func TestHealth_ByUptime(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		endpoint api.Endpoint
		want     Health
	}{
		{api.Endpoint{}, Healthy},
		{api.Endpoint{Uptime: new(95.0)}, Healthy},
		{api.Endpoint{Uptime: new(94.0)}, Degraded},
		{api.Endpoint{Uptime: new(79.0)}, Down},
		{api.Endpoint{Status: -2}, Degraded},
	} {
		if got := (&Route{Endpoint: tc.endpoint}).Health(); got != tc.want {
			t.Errorf("Health(%+v) = %v, want %v", tc.endpoint, got, tc.want)
		}
	}
}
