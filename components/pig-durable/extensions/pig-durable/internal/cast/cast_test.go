package cast

import "testing"

func TestAs_ZeroOnAnotherType(t *testing.T) {
	if As[string](any("a")) != "a" || As[string](1) != "" || As[int](nil) != 0 {
		t.Error("As gave the wrong value")
	}
}
