package pigquota

import (
	"testing"
)

func TestSources_AreOffByDefault(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}

	for _, src := range sources() {
		if src.enabled(quotaSettings{}) || src.fetch == nil || src.key == "" || seen[src.id] {
			t.Errorf("source %q", src.id)
		}

		seen[src.id] = true
	}
}
