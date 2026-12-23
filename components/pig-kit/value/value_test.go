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

func TestClone_SharesNothing(t *testing.T) {
	t.Parallel()

	inner := map[string]any{"b": 1}
	out := As[map[string]any](Clone(map[string]any{"a": []any{inner}}))
	As[map[string]any](As[[]any](out["a"])[0])["b"] = 2

	if inner["b"] != 1 {
		t.Error("the copy shares a map")
	}
}
