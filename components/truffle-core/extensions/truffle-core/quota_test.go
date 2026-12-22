package trufflecore

import (
	"testing"
)

func TestPickQuota_NeverShowsAnotherProviders(t *testing.T) {
	t.Parallel()

	all := map[string]quotaEntry{"a": {Provider: "a", UpdatedAt: 1}, "b": {Provider: "b", UpdatedAt: 2}}

	if pickQuota(all, "c") != nil || pickQuota(all, "a").Provider != "a" || pickQuota(all, "").Provider != "b" {
		t.Error("wrong quota picked")
	}

	if _, ok := parseQuota(map[string]any{"provider": "a"}); ok {
		t.Error("a quota without windows cannot be shown")
	}
}
