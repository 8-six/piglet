package stats

// Keys of a "usage" session entry and of its usage object.
const (
	keyType   = "type"
	keyKind   = "kind"
	keyUsage  = "usage"
	keyInput  = "input"
	keyOutput = "output"
	keyCost   = "cost"
)

// Extra is the model usage that extensions recorded on the branch with appendUsage, for one kind such as "subagent".
type Extra struct {
	Kind   string  `json:"kind"`
	Calls  int     `json:"calls"`
	Tokens int     `json:"tokens,omitempty"`
	Cost   float64 `json:"cost,omitempty"`
}

// ExtraUsage groups the branch's "usage" entries by kind, in the order each kind first appears. Entries of other types,
// and usage entries without a kind, are skipped.
func ExtraUsage(entries []map[string]any) []Extra {
	var out []Extra

	index := map[string]int{}

	for _, entry := range entries {
		if entry[keyType] != keyUsage {
			continue
		}

		kind, _ := entry[keyKind].(string)
		if kind == "" {
			continue
		}

		i, ok := index[kind]
		if !ok {
			i = len(out)
			index[kind] = i
			out = append(out, Extra{Kind: kind})
		}

		usage, _ := entry[keyUsage].(map[string]any)
		out[i].Calls++
		out[i].Tokens += usageTokens(usage)
		out[i].Cost += costTotal(usage)
	}

	return out
}

// usageTokens is a usage's totalTokens, or the sum of its parts when the provider left the total out.
func usageTokens(usage map[string]any) int {
	if total := jsonNumber(usage["totalTokens"]); total > 0 {
		return int(total)
	}

	parts := jsonNumber(usage[keyInput]) + jsonNumber(usage[keyOutput]) +
		jsonNumber(usage["cacheRead"]) + jsonNumber(usage["cacheWrite"])

	return int(parts)
}

// costTotal is a usage's cost.total in dollars; zero when the provider reported no price.
func costTotal(usage map[string]any) float64 {
	cost, _ := usage[keyCost].(map[string]any)

	return jsonNumber(cost["total"])
}

// jsonNumber reads a JSON number; anything else is zero.
func jsonNumber(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	default:
		return 0
	}
}
