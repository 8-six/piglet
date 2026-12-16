// Package opencodego reads OpenCode Go subscription usage.
package opencodego

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/8-six/truffle/extensions/truffle-quota/providers"
)

// Endpoint is the URL the usage is read from with a GET; the credential is sent to opencode.ai and nowhere else.ai.
const Endpoint = "https://opencode.ai/zen/go/v1/usage"

// Fetch requests usage with GET and never follows a redirect.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	body, err := providers.Get(ctx, client, Endpoint, providers.Bearer(token))
	if err != nil {
		return nil, fmt.Errorf("fetch usage: %w", err)
	}

	return Parse(body, time.Now())
}

// Provider is the ID PiG gives this provider; a quota is fetched only while the active model belongs to it.
const Provider = "opencode-go"

// Parse reads the rolling, weekly and monthly windows, from the "usage" object or from the top level.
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
		{"rolling", "5h", 5 * providers.Hour}, {"weekly", "Weekly", providers.Week}, {"monthly", "Monthly", 0},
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
