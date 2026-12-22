// Package cast reads values out of decoded JSON.
package cast

// As returns v as T, or T's zero value.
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
