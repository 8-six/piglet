package api

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Endpoint is one provider's offer of a model.
//
//nolint:tagliatelle // OpenRouter's names
type Endpoint struct {
	Provider string `json:"provider_name"`
	// Tag is the slug a routing rule names it by: provider[/variant][/region][/tier].
	Tag          string `json:"tag"`
	ModelID      string `json:"model_id"`
	Quantization string `json:"quantization"`
	Context      int    `json:"context_length"`
	MaxOutput    int    `json:"max_completion_tokens"`
	Price        Price  `json:"pricing"`
	// Parameters are the request parameters it supports, such as tools.
	Parameters []string `json:"supported_parameters"`
	// Status is 0 when OpenRouter routes to it as usual and negative when it holds it back.
	Status int `json:"status"`
	// Uptime and UptimeDay are percents over the last 30 minutes and the last day, nil without enough traffic.
	Uptime    *float64 `json:"uptime_last_30m"`
	UptimeDay *float64 `json:"uptime_last_1d"`
	// Latency is in milliseconds and Throughput in tokens per second, both nil without a key.
	Latency    *Percentiles `json:"latency_last_30m"`
	Throughput *Percentiles `json:"throughput_last_30m"`
	// ImplicitCache reports a prompt cache that needs no markers in the request.
	ImplicitCache bool `json:"supports_implicit_caching"`
}

// Percentiles are figures over the last 30 minutes.
type Percentiles struct {
	P50 float64 `json:"p50"`
}

// Price is in USD per token, as the decimal text OpenRouter sends.
//
//nolint:tagliatelle // OpenRouter's names
type Price struct {
	Prompt     string `json:"prompt"`
	Completion string `json:"completion"`
	CacheRead  string `json:"input_cache_read"`
	CacheWrite string `json:"input_cache_write"`
}

const million = 1_000_000

// PerMillion is a price in USD per million tokens, and whether there is one.
func PerMillion(price string) (float64, bool) {
	v, err := strconv.ParseFloat(price, 64)
	if err != nil || v < 0 {
		return 0, false
	}

	return v * million, true
}

// Tools reports whether the endpoint takes tool calls.
func (e *Endpoint) Tools() bool { return slices.Contains(e.Parameters, "tools") }

// Slug is the provider's part of the tag.
func (e *Endpoint) Slug() string {
	slug, _, _ := strings.Cut(e.Tag, "/")

	return slug
}

// Variant is what the tag has after the provider, "" for its standard endpoint.
func (e *Endpoint) Variant() string {
	_, variant, _ := strings.Cut(e.Tag, "/")

	return variant
}

// Endpoints reads the providers of a model. Endpoints with one tag cannot be told apart, so the first stands for them.
func (c Client) Endpoints(ctx context.Context, model string) ([]Endpoint, error) {
	var out struct {
		Endpoints []Endpoint `json:"endpoints"`
	}

	author, slug, _ := strings.Cut(BaseModel(model), "/")

	err := c.get(ctx, "/models/"+url.PathEscape(author)+"/"+url.PathEscape(slug)+"/endpoints", &out)
	if err != nil {
		return nil, err
	}

	seen := map[string]bool{}

	return slices.DeleteFunc(out.Endpoints, func(e Endpoint) bool {
		again := seen[e.Tag]
		seen[e.Tag] = true

		return again
	}), nil
}

// BaseModel is the model id without a routing variant, which PiG adds and OpenRouter's lists do not have.
func BaseModel(id string) string {
	return strings.TrimSuffix(strings.TrimSuffix(id, ":nitro"), ":floor")
}

// ZDR is the set of endpoints with zero data retention.
type ZDR map[string]bool

// Has reports whether e is in the set.
func (z ZDR) Has(e *Endpoint) bool { return z[zdrKey(e.ModelID, e.Tag)] }

// ZDR reads the endpoints with zero data retention, of every model: about 1 MiB.
func (c Client) ZDR(ctx context.Context) (ZDR, error) {
	var list []struct {
		ModelID string `json:"model_id"` //nolint:tagliatelle // OpenRouter's name
		Tag     string `json:"tag"`
	}

	err := c.get(ctx, "/endpoints/zdr", &list)
	if err != nil {
		return nil, err
	}

	out := make(ZDR, len(list))
	for _, e := range list {
		out[zdrKey(e.ModelID, e.Tag)] = true
	}

	return out, nil
}

func zdrKey(model, tag string) string { return model + " " + tag }

// Provider is a company that serves models on OpenRouter.
//
//nolint:tagliatelle // OpenRouter's names
type Provider struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
	// Headquarters and Datacenters are country codes, empty when unknown.
	Headquarters string   `json:"headquarters"`
	Datacenters  []string `json:"datacenters"`
	Privacy      string   `json:"privacy_policy_url"`
	StatusPage   string   `json:"status_page_url"`
}

// Providers reads every provider.
func (c Client) Providers(ctx context.Context) ([]Provider, error) {
	var out []Provider

	err := c.get(ctx, "/providers", &out)

	return out, err
}
