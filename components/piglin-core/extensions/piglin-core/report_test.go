package piglincore

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestUsageOf_KnowsNoTokensAfterACompaction(t *testing.T) {
	t.Parallel()

	tokens := 7

	if window, used, known := usageOf(&sdk.ContextUsage{Tokens: &tokens, ContextWindow: 10}); window != 10 ||
		used != 7 || !known {
		t.Errorf("usage = %d of %d, %v", used, window, known)
	}

	if window, _, known := usageOf(&sdk.ContextUsage{ContextWindow: 10}); window != 10 || known {
		t.Errorf("compacted = %d, %v", window, known)
	}

	if window, _, known := usageOf(nil); window != 0 || known {
		t.Errorf("no usage = %d, %v", window, known)
	}
}
