package engine

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// Validation errors recorded in diagnostics and returned from /prune set and /prune reload.
var (
	errNotBool        = errors.New("must be true or false")
	errNotInt         = errors.New("must be an integer")
	errNotNumber      = errors.New("must be a number")
	errNotList        = errors.New("must be an array of strings")
	errUnknownKind    = errors.New("unknown field type")
	errOutOfRange     = errors.New("must be in range")
	errNotObject      = errors.New("top level must be an object")
	errUnknownKey     = errors.New("unknown key")
	errNoSettingsFile = errors.New("no settings file location")
)

func (d fieldDef) validate(raw any) (any, error) {
	switch d.kind {
	case kindBool:
		v, ok := raw.(bool)
		if !ok {
			return nil, errNotBool
		}

		return v, nil
	case kindInt:
		v, ok := asFloat(raw)
		if !ok || math.Trunc(v) != v {
			return nil, errNotInt
		}

		return d.within(int(v))
	case kindNumber:
		v, ok := asFloat(raw)
		if !ok {
			return nil, errNotNumber
		}

		return d.withinFloat(v)
	case kindList:
		list, ok := asStringList(raw)
		if !ok {
			return nil, errNotList
		}

		return list, nil
	default:
		return nil, errUnknownKind
	}
}

func (d fieldDef) within(n int) (any, error) {
	if float64(n) < d.min || float64(n) > d.max {
		return nil, fmt.Errorf("%w from %g to %g", errOutOfRange, d.min, d.max)
	}

	return n, nil
}

func (d fieldDef) withinFloat(n float64) (any, error) {
	if n < d.min || n > d.max {
		return nil, fmt.Errorf("%w from %g to %g", errOutOfRange, d.min, d.max)
	}

	return n, nil
}

func asFloat(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}

func asStringList(raw any) ([]string, bool) {
	switch v := raw.(type) {
	case []string:
		return slices.Clone(v), true
	case []any:
		out := make([]string, 0, len(v))

		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}

			out = append(out, s)
		}

		return out, true
	default:
		return nil, false
	}
}

func asBool(v any) bool {
	b, _ := v.(bool)

	return b
}

func asInt(v any) int {
	n, _ := v.(int)

	return n
}

func asNumber(v any) float64 {
	f, _ := v.(float64)

	return f
}

func asStrings(v any) []string {
	s, _ := v.([]string)

	return s
}
