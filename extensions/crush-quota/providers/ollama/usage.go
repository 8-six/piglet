// Package ollama reads Ollama Cloud subscription usage.
package ollama

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// Provider is the provider ID Ollama Cloud is registered under in PiG, which has no built-in provider of that name.
const Provider = "ollama-cloud"

// Parse reads the session and weekly limits, each a usage fraction from 0 to 1. The endpoint gives no reset time, so
// the windows carry none. A limit with a missing or non-numeric usage is left out.
func Parse(body []byte, now time.Time) (*providers.Quota, error) {
	var top map[string]json.RawMessage

	err := json.Unmarshal(body, &top)
	if err != nil {
		return nil, fmt.Errorf("decode usage response: %w", err)
	}

	limits := providers.Object(top["limits"])
	q := &providers.Quota{Provider: Provider, UpdatedAt: now.Unix()}

	for _, entry := range []struct {
		key, label string
		seconds    int64
	}{
		{"session", "5h", 5 * providers.Hour},
		{"weekly", "Weekly", providers.Week},
	} {
		fraction, ok := providers.Number(providers.Object(limits[entry.key])["usage"])
		if !ok {
			continue
		}

		q.Windows = append(q.Windows, providers.Window{
			ID: entry.key, Label: entry.label, Used: providers.UsedPercent(fraction, 1), Seconds: entry.seconds,
		})
	}

	if len(q.Windows) == 0 {
		return nil, providers.ErrNoData
	}

	return q, nil
}
