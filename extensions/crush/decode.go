package crush

import "encoding/json"

// str is v as a string, or "" when it is not one.
func str(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}

	return s
}

// decode copies an event payload, which arrives as a struct in-process and as a map over the wire, into out.
func decode(data, out any) bool {
	raw, err := json.Marshal(data)
	if err != nil {
		return false
	}

	return json.Unmarshal(raw, out) == nil
}
