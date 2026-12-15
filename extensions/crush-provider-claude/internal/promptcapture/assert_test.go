package promptcapture

import "testing"

// mustAs is v as a T; the test stops when it is not one.
func mustAs[T any](t *testing.T, v any) T {
	t.Helper()

	x, ok := v.(T)
	if !ok {
		t.Fatalf("%T is not a %T", v, x)
	}

	return x
}
