// Package value reads the loosely typed values of PiG's JSON payloads: tool arguments, event data and session entries.
package value

// As is v as a T, the zero value when it is not one, so a missing or misshapen field reads as empty instead of failing.
//
//nolint:ireturn // a generic cast returns its type parameter
func As[T any](v any) T {
	t, ok := v.(T)
	if !ok {
		var zero T

		return zero
	}

	return t
}
