package piglincore

import (
	"testing"
)

func TestPickQuota_NeverShowsAnotherProviders(t *testing.T) {
	t.Parallel()

	all := map[string]quotaEntry{"a": {Provider: "a", UpdatedAt: 1}, "b": {Provider: "b", UpdatedAt: 2}}

	if pickQuota(all, "c") != nil || pickQuota(all, "a").Provider != "a" || pickQuota(all, "").Provider != "b" {
		t.Error("wrong quota picked")
	}
}

func TestParseQuota_NeedsAFigure(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		quota map[string]any
		want  bool
	}{
		"nothing": {map[string]any{}, false},
		"nulls":   {map[string]any{"windows": nil, "credits": nil, "spend": nil, "analytics": nil}, false},
		"balance": {map[string]any{"windows": nil, "credits": map[string]any{"balance": "$1"}}, true},
		"figure":  {map[string]any{"analytics": []any{map[string]any{"label": "Used"}}}, true},
	} {
		tc.quota["provider"] = "a"

		if _, ok := parseQuota(tc.quota); ok != tc.want {
			t.Errorf("%s: parseQuota() is ok = %v", name, ok)
		}
	}
}
