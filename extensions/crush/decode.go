package crush

import "encoding/json"

// decode copies an event payload, which arrives as a struct in-process and as a map over the wire, into out.
func decode(data, out any) bool {
	raw, err := json.Marshal(data)
	if err != nil {
		return false
	}

	return json.Unmarshal(raw, out) == nil
}
