package value

import (
	"testing"
)

func TestAs_IsZeroForAnotherType(t *testing.T) {
	t.Parallel()

	if As[string]("a") != "a" || As[string](1) != "" || As[int](nil) != 0 {
		t.Error("wrong value")
	}
}
