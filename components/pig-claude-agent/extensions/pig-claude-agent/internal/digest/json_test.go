package digest

import (
	"crypto/sha256"
	"math"
	"slices"
	"testing"
)

func TestJSNumber_MatchesJavaScript(t *testing.T) {
	for in, want := range map[float64]string{
		0: "0", math.Copysign(0, -1): "0", 1: "1", -1.5: "-1.5", 1e20: "100000000000000000000",
		1e21: "1e+21", 1e-6: "0.000001", 1e-7: "1e-7", -2.5e-9: "-2.5e-9",
	} {
		if got := jsNumber(in); got != want {
			t.Errorf("jsNumber(%g) = %q, want %q", in, got, want)
		}
	}
}

func TestUTF16Less_OrdersByCodeUnit(t *testing.T) {
	// An astral rune starts with a surrogate, which sorts below U+FF5E although its code point is higher.
	keys := []string{"～", "😀", "b", "ab", "a"}
	slices.SortFunc(keys, func(a, b string) int {
		if utf16Less(a, b) {
			return -1
		}

		if utf16Less(b, a) {
			return 1
		}

		return 0
	})

	if want := []string{"a", "ab", "b", "😀", "～"}; !slices.Equal(keys, want) {
		t.Errorf("order = %v", keys)
	}
}

func TestWriteJSON_CanonicalForm(t *testing.T) {
	hashOf := func(v any) string {
		h := sha256.New()

		err := writeJSON(h, v)
		if err != nil {
			t.Fatal(err)
		}

		return string(h.Sum(nil))
	}
	a := map[string]any{"n": 1, "l": []map[string]any{{"x": nil, "y": true}}}
	b := map[string]any{"l": []any{map[string]any{"y": true, "x": nil}}, "n": int64(1)}

	if hashOf(a) != hashOf(b) {
		t.Error("equal values hash differently")
	}

	if hashOf("1") == hashOf(1.0) {
		t.Error("a string hashes like a number")
	}

	for _, v := range []any{math.NaN(), math.Inf(1), struct{}{}, []any{math.NaN()}} {
		err := writeJSON(sha256.New(), v)
		if err == nil {
			t.Errorf("writeJSON(%v) did not fail", v)
		}
	}
}
