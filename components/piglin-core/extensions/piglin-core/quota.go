package piglincore

import (
	"encoding/json"
)

// Plan quota published on the event bus by provider extensions.

// quotaEntry is a published quota: the payload as JSON, and the few fields the extension itself reads.
type quotaEntry struct {
	Provider  string        `json:"provider"`
	UpdatedAt int64         `json:"updatedAt"`
	Windows   []quotaWindow `json:"windows"`

	Credits   *json.RawMessage  `json:"credits"`
	Spend     *json.RawMessage  `json:"spend"`
	Analytics []json.RawMessage `json:"analytics"`

	raw json.RawMessage
}

// Raw is the payload as it came, which the live state relays to the frontend untouched.
func (e quotaEntry) Raw() json.RawMessage { return e.raw }

// hasFigures reports whether there is anything to show.
func (e quotaEntry) hasFigures() bool {
	return len(e.Windows)+len(e.Analytics) > 0 || e.Credits != nil || e.Spend != nil
}

// parseQuota reads an event payload; ok is false without provider or figures.
func parseQuota(data any) (quotaEntry, bool) {
	raw, err := json.Marshal(data)
	if err != nil {
		return quotaEntry{}, false
	}

	var q quotaEntry

	err = json.Unmarshal(raw, &q)
	if err != nil || q.Provider == "" || !q.hasFigures() {
		return quotaEntry{}, false
	}

	q.raw = raw

	return q, true
}

// pickQuota is the quota to show for provider: its own, never another provider's.
func pickQuota(all map[string]quotaEntry, provider string) *quotaEntry {
	if q, ok := all[provider]; ok {
		return &q
	}

	if provider != "" {
		return nil
	}

	var best *quotaEntry

	for _, q := range all {
		if best == nil || q.UpdatedAt > best.UpdatedAt {
			best = &q
		}
	}

	return best
}

// quotaWindow is the part of a published window the context report shows.
type quotaWindow struct {
	Label    string  `json:"label"`
	Used     float64 `json:"used"`
	ResetsAt int64   `json:"resetsAt,omitempty"`
}
