package crush

// quotaEntry, parseQuota and pickQuota read the plan quota a provider's extension publishes on the event bus and pick
// the one that belongs to the model in use. docs/ref/quota.md describes the payload.

import (
	"encoding/json"
)

// quotaEntry is a published quota: the payload as JSON, and the few fields the extension itself reads.
type quotaEntry struct {
	Provider  string        `json:"provider"`
	UpdatedAt int64         `json:"updatedAt"`
	Windows   []quotaWindow `json:"windows"`

	raw json.RawMessage
}

// Raw is the payload as it came, which the live file relays to the frontend untouched.
func (e quotaEntry) Raw() json.RawMessage { return e.raw }

// parseQuota reads an event payload, which arrives as a struct in-process and as a map over the wire; ok is false for
// one that names no provider or has no window, which cannot be shown.
func parseQuota(data any) (quotaEntry, bool) {
	raw, err := json.Marshal(data)
	if err != nil {
		return quotaEntry{}, false
	}

	var q quotaEntry

	err = json.Unmarshal(raw, &q)
	if err != nil || q.Provider == "" || len(q.Windows) == 0 {
		return quotaEntry{}, false
	}

	q.raw = raw

	return q, true
}

// pickQuota is the quota to show for provider: its own, never another provider's. With no provider known, the most
// recently updated one.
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
