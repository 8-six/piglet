package pigquota

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/8-six/truffle/extensions/pig-quota/providers"
)

// published keeps the last quota of each provider seen on [providers.Channel], from this extension and from any other.
// The zero value is ready and it is safe for concurrent use.
type published struct {
	mu         sync.Mutex // guards byProvider
	byProvider map[string]providers.Quota
}

// Store keeps an event payload, a struct in-process and a map over the wire; one that names no provider or has no
// window is ignored.
func (p *published) Store(data any) bool {
	raw, err := json.Marshal(data)
	if err != nil {
		return false
	}

	var q providers.Quota

	err = json.Unmarshal(raw, &q)
	if err != nil || q.Provider == "" || len(q.Windows) == 0 {
		return false
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.byProvider == nil {
		p.byProvider = map[string]providers.Quota{}
	}

	p.byProvider[q.Provider] = q

	return true
}

// Of returns the quota of provider, or with an unknown provider every quota, in the providers' order.
func (p *published) Of(provider string) []providers.Quota {
	p.mu.Lock()
	defer p.mu.Unlock()

	if provider != "" {
		if q, ok := p.byProvider[provider]; ok {
			return []providers.Quota{q}
		}

		return nil
	}

	out := make([]providers.Quota, 0, len(p.byProvider))
	for _, name := range slices.Sorted(maps.Keys(p.byProvider)) {
		out = append(out, p.byProvider[name])
	}

	return out
}

// Status is the one-line form of provider's windows, such as "5 hours 23% · 7 days 91%"; "" without figures.
func (p *published) Status(provider string) string {
	if provider == "" {
		return ""
	}

	var parts []string

	for _, q := range p.Of(provider) {
		for _, w := range q.Windows {
			parts = append(parts, fmt.Sprintf("%s %.0f%%", w.Label, w.Used))
		}
	}

	return strings.Join(parts, " · ")
}
