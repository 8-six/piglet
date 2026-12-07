package codex

import (
	"encoding/json"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

func spend(raw json.RawMessage) *providers.Spend {
	var s struct {
		Reached bool            `json:"reached"`
		Limit   json.RawMessage `json:"individual_limit"` //nolint:tagliatelle // the provider's field
	}

	if !read(raw, &s) {
		return nil
	}

	out := providers.Spend{Reached: s.Reached}

	var limit float64
	if read(s.Limit, &limit) {
		out.Limit = &limit
	}

	if !out.Reached && out.Limit == nil {
		return nil
	}

	return &out
}
