package crushcacheawareprune

import (
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

func TestMessageEndIgnoresUnrelatedMessage(t *testing.T) {
	p := engine.NewState()

	result, err := messageEnd(p)(sdk.Context{}, map[string]any{"message": map[string]any{"role": "user"}})
	if err != nil || result != nil || p.Figures(0, nil).CacheState != "unknown" {
		t.Fatalf("result %v error %v figures %+v", result, err, p.Figures(0, nil))
	}
}
