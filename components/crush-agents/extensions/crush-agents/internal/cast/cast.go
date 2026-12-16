// Package cast reads values out of decoded JSON.
package cast

// As is v as a T, or T's zero value when v holds something else.
func As[T any](v any) T {
	t, ok := v.(T)
	if !ok {
		var zero T

		return zero
	}

	return t
}
