package digest

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Wire names the package matches in several places.
const (
	blockText  = "text"
	blockImage = "image"
)

// writeString frames a string by its JavaScript length (UTF-16 code units) and writes it as UTF-16LE, as the TypeScript
// does.
func writeString(h hash.Hash, s string) {
	units := utf16.Encode([]rune(s))
	_, _ = fmt.Fprintf(h, "s%d:", len(units))

	buf := make([]byte, bytesPerUnit*len(units))
	for i, u := range units {
		binary.LittleEndian.PutUint16(buf[bytesPerUnit*i:], u)
	}

	_, _ = h.Write(buf)
}

// jsNumber renders a float as JavaScript's String(n): decimal when 1e-6 <= |n| < 1e21, exponent form otherwise, with
// the shortest digits that round-trip.
func jsNumber(f float64) string {
	if f == 0 {
		return "0" // -0 too
	}

	if abs := math.Abs(f); abs >= 1e-6 && abs < 1e21 {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}

	s := strconv.FormatFloat(f, 'e', -1, 64)
	mant, exp, _ := strings.Cut(s, "e")
	sign := exp[:1]
	exp = strings.TrimLeft(exp[1:], "0")

	return mant + "e" + sign + exp
}

// writeJSON canonicalises a JSON value: object keys sorted, numbers as JavaScript renders them.
func writeJSON(h hash.Hash, v any) error { //nolint:cyclop,funlen,gocognit // port of the reference
	switch x := v.(type) {
	case nil:
		_, _ = h.Write([]byte("null;"))
	case string:
		writeString(h, x)
	case bool:
		if x {
			_, _ = h.Write([]byte("b1"))
		} else {
			_, _ = h.Write([]byte("b0"))
		}
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
			return errors.New("tool arguments must contain finite JSON numbers")
		}

		n := jsNumber(x)
		_, _ = fmt.Fprintf(h, "d%d:%s", len(n), n)
	case int:
		return writeJSON(h, float64(x))
	case int64:
		return writeJSON(h, float64(x))
	case []any:
		_, _ = h.Write([]byte("a["))

		for _, item := range x {
			err := writeJSON(h, item)
			if err != nil {
				return err
			}
		}

		_, _ = h.Write([]byte("]a"))
	case []map[string]any:
		items := make([]any, len(x))
		for i, m := range x {
			items[i] = m
		}

		return writeJSON(h, items)
	case map[string]any:
		_, _ = h.Write([]byte("o{"))

		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}

		slices.SortFunc(keys, func(a, b string) int {
			switch {
			case utf16Less(a, b):
				return -1
			case utf16Less(b, a):
				return 1
			}

			return 0
		})

		for _, k := range keys {
			writeString(h, k)

			err := writeJSON(h, x[k])
			if err != nil {
				return err
			}
		}

		_, _ = h.Write([]byte("}o"))
	default:
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return fmt.Errorf("unsupported tool argument value: %T", v)
	}

	return nil
}

// utf16Less orders strings by UTF-16 code units, as JavaScript's default sort does.
func utf16Less(a, b string) bool {
	ua, ub := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	for i := 0; i < len(ua) && i < len(ub); i++ {
		if ua[i] != ub[i] {
			return ua[i] < ub[i]
		}
	}

	return len(ua) < len(ub)
}
