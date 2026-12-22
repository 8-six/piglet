package catalog

import (
	"slices"
	"strconv"
	"strings"
)

// The APIs a model can speak, as PiG names them.
const (
	apiCompletions = "openai-completions"
	apiResponses   = "openai-responses"
	apiMessages    = "anthropic-messages"
)

// The thinking levels and the model fields more than one place names.
const (
	levelLow    = "low"
	levelMedium = "medium"
	levelHigh   = "high"
	fieldInput  = "input"
)

const (
	defaultContext = 128_000
	defaultOutput  = 16_384
	microsPerUnit  = 1e6
)

// model is PiG's definition of one catalog entry; ok is false for an entry that is not a usable chat model.
func (c Client) model(entry map[string]any) (map[string]any, bool) {
	kind := text(entry["kind"])
	active, known := entry["is_active"].(bool)
	soon, _ := entry["coming_soon"].(bool)

	if id(entry) == "" || kind != "" && kind != "chat" || known && !active || soon {
		return nil, false
	}

	root := strings.TrimRight(c.Root, "/")
	api, base := apiCompletions, root+"/v1"

	switch strings.ToLower(text(entry["provider"])) {
	case "anthropic":
		api, base = apiMessages, root // the Messages client appends /v1/messages itself
	case "openai":
		api = apiResponses
	default: // every other vendor speaks Chat Completions
	}

	efforts := strs(entry["reasoning_efforts"])
	model := map[string]any{
		"id": id(entry), "name": name(entry), "api": api, "baseUrl": base,
		"reasoning":     len(efforts) > 0 || has(entry["capabilities"], "reasoning"),
		fieldInput:      inputs(entry),
		"contextWindow": int(first(entry, defaultContext, "context_window", "context_length")),
		"maxTokens":     int(first(entry, defaultOutput, "max_output", "max_output_tokens", "max_completion_tokens")),
		"cost":          cost(entry),
		"compat":        compat(id(entry), api, len(efforts) > 0),
	}

	if len(efforts) > 0 {
		model["thinkingLevelMap"] = levels(api, efforts)
	}

	return model, true
}

// levels maps PiG's thinking levels to the efforts the model takes; a nil level is one it does not take. A Messages
// model can always turn thinking off, so its "off" is left to PiG.
func levels(api string, efforts []string) map[string]any {
	out := map[string]any{}

	for _, level := range []string{"minimal", levelLow, levelMedium, levelHigh, "xhigh", "max"} {
		out[level] = nil
		if slices.Contains(efforts, level) {
			out[level] = level
		}
	}

	switch {
	case slices.Contains(efforts, "none"):
		out["off"] = "none"
	case api != apiMessages:
		out["off"] = nil
	default: // off is left to PiG
	}

	return out
}

func compat(model, api string, efforts bool) map[string]any {
	switch api {
	case apiMessages:
		// Claude 5 models refuse a fixed thinking budget.
		return map[string]any{"forceAdaptiveThinking": true}
	case apiResponses:
		return map[string]any{"supportsDeveloperRole": false}
	}

	lower := strings.ToLower(model)
	deepseek := strings.HasPrefix(lower, "deepseek")

	format := "openai"
	if deepseek || strings.HasPrefix(lower, "glm") {
		format = "deepseek"
	}

	return map[string]any{
		"supportsStore": false, "supportsDeveloperRole": false, "supportsReasoningEffort": efforts,
		"maxTokensField": "max_tokens", "thinkingFormat": format,
		"requiresReasoningContentOnAssistantMessages": deepseek,
	}
}

// cost is the price of a million tokens in dollars, at the off-peak rate where the model has one.
func cost(entry map[string]any) map[string]any {
	price := func(keys ...string) float64 { return first(entry, 0, keys...) / microsPerUnit }
	out := map[string]any{
		fieldInput:   price("offpeak_input_price_micros_per_mtok", "input_price_micros_per_mtok"),
		"output":     price("offpeak_output_price_micros_per_mtok", "output_price_micros_per_mtok"),
		"cacheRead":  price("offpeak_cached_input_price_micros_per_mtok", "cached_input_price_micros_per_mtok"),
		"cacheWrite": price("cache_write_price_micros_per_mtok"),
	}

	above := first(entry, 0, "high_rate_threshold_tokens")
	if above <= 0 {
		return out
	}

	tier := map[string]any{"inputTokensAbove": int(above)}

	for field, key := range map[string]string{
		fieldInput: "high_input_price_micros_per_mtok", "output": "high_output_price_micros_per_mtok",
		"cacheRead":  "high_cached_input_price_micros_per_mtok",
		"cacheWrite": "high_cache_write_price_micros_per_mtok",
	} {
		tier[field] = out[field]
		if high := price(key); high > 0 {
			tier[field] = high
		}
	}

	out["tiers"] = []any{tier}

	return out
}

func inputs(entry map[string]any) []any {
	architecture, _ := entry["architecture"].(map[string]any)
	if has(entry["capabilities"], "vision") || has(architecture["input_modalities"], "image") {
		return []any{"text", "image"}
	}

	return []any{"text"}
}

// id is the model's id: "code" in the public catalog, "id" in the account catalog.
func id(entry map[string]any) string {
	if code := text(entry["code"]); code != "" {
		return code
	}

	return text(entry["id"])
}

func name(entry map[string]any) string {
	if n := text(entry["name"]); n != "" {
		return n
	}

	return id(entry)
}

// has reports whether a capability list, or a capability object, names capability.
func has(value any, capability string) bool {
	if object, ok := value.(map[string]any); ok {
		named, _ := object[capability].(bool)

		return named
	}

	return slices.Contains(strs(value), capability)
}

// first is the first positive number among the keys, or fallback.
func first(entry map[string]any, fallback float64, keys ...string) float64 {
	for _, key := range keys {
		number, ok := entry[key].(float64)
		if !ok {
			number, _ = strconv.ParseFloat(text(entry[key]), 64)
		}

		if number > 0 {
			return number
		}
	}

	return fallback
}

func text(value any) string {
	s, _ := value.(string)

	return strings.TrimSpace(s)
}

func strs(value any) []string {
	list, _ := value.([]any)

	var out []string

	for _, item := range list {
		if s := text(item); s != "" {
			out = append(out, s)
		}
	}

	return out
}
