package crushprovidersubq

import (
	"encoding/json"
	"strings"
	"time"
)

// model is one entry of SubQ's model list, as GET /v1/models returns it.
type model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// catalog turns SubQ's list into PiG model definitions. The list carries only IDs and names, so what a model can do
// comes from its family (docs.subq.ai, "Models"): Savant is a chat model, Snap a decision model on PiG's system-one
// classifier API. An ID of another family, or one past its shutdown date at now, is left out.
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
//
//nolint:gochecknoglobals // a fixed table
var deprecated = map[string]time.Time{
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

// savant is a Savant chat model. It always reasons and refuses "none", so off is removed. It runs low, high and max,
// and accepts minimal, medium and xhigh as low, high and max, so those are sent as the effort SubQ runs. Temperature
// is accepted only at 1, which is its default, so no sampling parameters are sent. Every token is free.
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
		Input:         []string{"text", "image"},
		ContextWindow: snapContext,
		Cost:          cost{Input: snapInputCost},
	}
}
