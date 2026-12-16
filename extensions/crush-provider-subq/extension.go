// Package crushprovidersubq registers SubQ (docs.subq.ai) as a model provider.
package crushprovidersubq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("crush-provider-subq")

	e.RegisterProvider(providerName, provider())

	return e
}

// model is one entry of SubQ's model list, as GET /v1/models returns it.
type model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// catalog turns SubQ's list into PiG model definitions.
func catalog(list []model, now time.Time) []map[string]any {
	out := make([]map[string]any, 0, len(list))

	for _, m := range list {
		if shutdown, ok := deprecated[m.ID]; ok && !now.Before(shutdown) {
			continue
		}

		name := m.Name
		if name == "" {
			name = m.ID
		}

		switch {
		case strings.HasPrefix(m.ID, "subq-savant-"):
			out = append(out, savant(m.ID, name).object())
		case strings.HasPrefix(m.ID, "subq-snap-"):
			out = append(out, snap(m.ID, name).object())
		default:
		}
	}

	return out
}

// known is the list registered before the first refresh, and kept when PiG runs without network.
func known() []any {
	models := catalog([]model{
		{ID: "subq-savant-latest", Name: "SubQ Savant Latest"},
		{ID: "subq-savant-1.4", Name: "SubQ Savant 1.4"},
		{ID: "subq-snap-latest", Name: "SubQ Snap Latest"},
		{ID: "subq-snap-1.3", Name: "SubQ Snap 1.3"},
	}, time.Time{})

	out := make([]any, 0, len(models))
	for _, m := range models {
		out = append(out, m)
	}

	return out
}

// deprecated are the shutdown dates of SubQ's retired IDs (docs.subq.ai, "Deprecated models"); the model list still
// returns some of them.
var deprecated = map[string]time.Time{ //nolint:gochecknoglobals // fixed table
	"subq-snap-1.2":     time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC),
	"subq-preview":      time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
	"subq-1p2-medium":   time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
	"subq-snap-1.1":     time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC),
	"subq-snap-preview": time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC),
}

// definition is a PiG model definition (ProviderModelConfig), for both of SubQ's kinds; a field a kind has no use for
// stays empty and is left out.
type definition struct {
	Type             string             `json:"type"`
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	API              string             `json:"api"`
	BaseURL          string             `json:"baseUrl"`
	Reasoning        bool               `json:"reasoning,omitempty"`
	ThinkingLevelMap map[string]*string `json:"thinkingLevelMap,omitempty"`
	Input            []string           `json:"input"`
	ContextWindow    int                `json:"contextWindow"`
	MaxTokens        int                `json:"maxTokens,omitempty"`
	Cost             cost               `json:"cost"`
	Compat           map[string]any     `json:"compat,omitempty"`
}

// cost is in dollars per million tokens.
type cost struct {
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cacheRead"`
	CacheWrite float64 `json:"cacheWrite"`
}

// object is d as the JSON object PiG reads.
func (d definition) object() map[string]any {
	raw, err := json.Marshal(d)
	if err != nil {
		return nil
	}

	var out map[string]any

	err = json.Unmarshal(raw, &out)
	if err != nil {
		return nil
	}

	return out
}

// Savant's limits: a 4M-token window, of which up to 128k is output.
const (
	savantContext   = 4_000_000
	savantMaxTokens = 128_000
)

// savant is a Savant chat model.
func savant(id, name string) definition {
	effort := func(s string) *string { return &s }

	return definition{
		Type: "chat", ID: id, Name: name, API: "openai-completions", BaseURL: baseURL,
		Reasoning: true,
		ThinkingLevelMap: map[string]*string{
			"off": nil, "minimal": effort("low"), "low": effort("low"), "medium": effort("high"),
			"high": effort("high"), "xhigh": effort("max"), "max": effort("max"),
		},
		Input:         []string{"text", "image"},
		ContextWindow: savantContext,
		MaxTokens:     savantMaxTokens,
		Compat:        map[string]any{"supportsDeveloperRole": false, "supportsStore": false},
	}
}

// snapContext is Snap's window, 384K tokens.
const snapContext = 384 * 1024

// snapInputCost is Snap's text input price; image input costs twice that, which PiG's cost has no field for, and output
// is free.
const snapInputCost = 0.04

// snap is a Snap decision model, on the Decisions endpoint (POST /v1/systemone) that PiG's system-one classifier API
// calls.
func snap(id, name string) definition {
	return definition{
		Type: "classifier", ID: id, Name: name, API: "typesafe-system-one", BaseURL: baseURL,
		Input: []string{"text", "image"}, ContextWindow: snapContext, Cost: cost{Input: snapInputCost},
	}
}

// providerName is the provider ID models show under, as "subq/subq-savant-latest".
const providerName = "subq"

// SubQ's API root: chat at /chat/completions, decisions at /systemone, the model list at /models.
const baseURL = "https://api.subq.ai/v1"

// provider is SubQ's provider: its name, endpoint and key, the models it is known to serve, and a refresh that asks
// SubQ which models the key can use (see [refresh]).
func provider() sdk.ProviderConfig {
	return sdk.ProviderConfig{ //nolint:gosec // apiKey is the name of a variable, not a key
		"name":          "SubQ",
		"api":           "openai-completions",
		"baseUrl":       baseURL,
		"apiKey":        "SUBQ_API_KEY",
		"authHeader":    true,
		"models":        known(),
		"refreshModels": sdk.ProviderRefreshModelsFunc(refresh),
	}
}

// refresh asks SubQ which models the key can use (GET /v1/models) and replaces the list with them.
func refresh(rc sdk.RefreshModelsContext) ([]map[string]any, error) {
	if !rc.AllowNetwork {
		return nil, nil
	}

	ctx := rc.Signal
	if ctx == nil {
		ctx = context.Background()
	}

	root := rc.BaseURL
	if root == "" {
		root = baseURL
	}

	list, err := fetchModels(ctx, http.DefaultClient, root, rc.Credential.String("key"))
	if err != nil {
		return nil, err
	}

	models := catalog(list, time.Now())
	if len(models) == 0 {
		return nil, nil
	}

	return models, nil
}

// fetchTimeout bounds the model list request.
const fetchTimeout = 10 * time.Second

// maxListBytes bounds the model list body.
const maxListBytes = 1 << 20

var errStatus = errors.New("unexpected status")

func fetchModels(ctx context.Context, client *http.Client, root, key string) ([]model, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, root+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("build subq model list request: %w", err)
	}

	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list subq models: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list subq models: %w %d", errStatus, resp.StatusCode)
	}

	var body struct {
		Data []model `json:"data"`
	}

	err = json.NewDecoder(io.LimitReader(resp.Body, maxListBytes)).Decode(&body)
	if err != nil {
		return nil, fmt.Errorf("decode subq model list: %w", err)
	}

	return body.Data, nil
}
