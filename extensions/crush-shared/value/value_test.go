package value

import "testing"

func TestAsReadsTheTypeOrTheZeroValue(t *testing.T) {
	if got := As[string]("x"); got != "x" {
		t.Errorf("As[string](x) = %q", got)
	}

	if got := As[string](3.0); got != "" {
		t.Errorf("As[string](3.0) = %q, want empty", got)
	}

	if got := As[map[string]any](nil); got != nil {
		t.Errorf("As[map](nil) = %v, want nil", got)
	}

	if got := As[float64](2.5); got != 2.5 {
		t.Errorf("As[float64](2.5) = %v", got)
	}
}
