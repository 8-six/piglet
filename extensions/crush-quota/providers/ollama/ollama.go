// Package ollama reads Ollama Cloud subscription usage.
package ollama

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// Endpoint is the URL the usage is read from with a GET; the credential is sent to ollama.com and nowhere else.com.
const Endpoint = "https://ollama.com/api/usage"

// Fetch requests usage with GET and never follows a redirect.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	body, err := providers.Get(ctx, client, Endpoint, providers.Bearer(token))
	if err != nil {
		return nil, fmt.Errorf("fetch usage: %w", err)
	}

	return Parse(body, time.Now())
}

// Provider is the provider ID Ollama Cloud is registered under in PiG, which has no built-in provider of that name.
const Provider = "ollama-cloud"

// Parse reads the session and weekly limits, each a usage fraction from 0 to 1.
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
		{"session", "5h", 5 * providers.Hour}, {"weekly", "Weekly", providers.Week},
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
