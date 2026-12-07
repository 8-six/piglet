package providers

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"
)

// Object decodes raw as an object, or returns nil when it is anything else.
func Object(raw json.RawMessage) map[string]json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return nil
	}

	return obj
}

// List decodes raw as an array, or returns nil when it is anything else.
func List(raw json.RawMessage) []json.RawMessage {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}

	return list
}

// Number reads a finite number, written as a JSON number or as a string such as "12.5".
func Number(raw json.RawMessage) (float64, bool) {
	if string(raw) == "null" {
		return 0, false
	}

	var value float64
	if json.Unmarshal(raw, &value) == nil {
		return value, !math.IsNaN(value) && !math.IsInf(value, 0)
	}

	var text string
	if json.Unmarshal(raw, &text) != nil {
		return 0, false
	}

	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)

	return value, err == nil && !math.IsNaN(value) && !math.IsInf(value, 0)
}

// Text reads a string, or "" for anything else.
func Text(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return ""
	}

	return strings.TrimSpace(text)
}

// millisecondsFrom is the smallest Unix time in milliseconds; a smaller number is taken as seconds.
const millisecondsFrom = 1e11

// Time reads a moment as Unix seconds: a number of seconds or milliseconds, or an RFC 3339 string. It returns 0 when
// the field is missing or unreadable.
func Time(raw json.RawMessage) int64 {
	if value, ok := Number(raw); ok {
		if value <= 0 {
			return 0
		}

		if value > millisecondsFrom {
			value /= 1000
		}

		return int64(value)
	}

	parsed, err := time.Parse(time.RFC3339, Text(raw))
	if err != nil {
		return 0
	}

	return parsed.Unix()
}
