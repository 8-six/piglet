package pigquota

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/8-six/piglin/extensions/pig-quota/providers"
)

// published keeps the last quota of each provider. The zero value is ready; safe for concurrent use.
type published struct {
	mu         sync.Mutex // guards byProvider
	byProvider map[string]providers.Quota
}

// Store keeps an event payload, ignoring one without provider or figures.
func (p *published) Store(data any) bool {
	raw, err := json.Marshal(data)
	if err != nil {
		return false
	}

	var q providers.Quota

	err = json.Unmarshal(raw, &q)
	if err != nil || q.Provider == "" || !q.HasFigures() {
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

// Status is the one-line form of provider's windows, such as "5 hours 23% · 7 days 91%", or without any of its balance,
// such as "Credits $4.20"; "" without either.
func (p *published) Status(provider string) string {
	if provider == "" {
		return ""
	}

	var parts []string

	for _, q := range p.Of(provider) {
		for _, w := range q.Windows {
			parts = append(parts, fmt.Sprintf("%s %.0f%%", w.Label, w.Used))
		}

		if len(q.Windows) == 0 && q.Credits != nil && q.Credits.Balance != "" {
			parts = append(parts, "Credits "+q.Credits.Balance)
		}
	}

	return strings.Join(parts, " · ")
}
