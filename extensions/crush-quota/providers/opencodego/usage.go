// Package opencodego reads OpenCode Go subscription usage.
package opencodego

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// Provider is the ID PiG gives this provider; a quota is fetched only while the active model belongs to it.
const Provider = "opencode-go"

// Parse reads the rolling, weekly and monthly windows, from the "usage" object or from the top level. A window whose
// percent is missing or outside 0 to 100 is left out. The month has no fixed length, so its window carries none.
func Parse(body []byte, now time.Time) (*providers.Quota, error) {
	var top map[string]json.RawMessage

	err := json.Unmarshal(body, &top)
	if err != nil {
		return nil, fmt.Errorf("decode usage response: %w", err)
	}

	usageData := top
	if nested := providers.Object(top["usage"]); nested != nil {
		usageData = nested
	}

	q := &providers.Quota{Provider: Provider, UpdatedAt: now.Unix()}

	for _, entry := range []struct {
		key, label string
		seconds    int64
	}{
		{"rolling", "5h", 5 * providers.Hour},
		{"weekly", "Weekly", providers.Week},
		{"monthly", "Monthly", 0},
	} {
		obj := providers.Object(usageData[entry.key])

		used, ok := providers.Number(obj["percent"])
		if !ok || used < 0 || used > 100 {
			continue
		}

		q.Windows = append(q.Windows, providers.Window{
			ID: entry.key, Label: entry.label, Used: used, ResetsAt: providers.Time(obj["resetsAt"]), Seconds: entry.seconds,
		})
	}

	if len(q.Windows) == 0 {
		return nil, providers.ErrNoData
	}

	return q, nil
}
