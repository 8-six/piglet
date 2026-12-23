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
	// Tier is the service tier: flex, priority or ultrafast, "" for the standard one.
	Tier string `json:"service_tier"`
	// OptIn reports that OpenRouter leaves the endpoint alone unless its tier is asked for.
	OptIn bool `json:"-"`
}

// The service tiers that have a price and a queue of their own.
const (
	TierFlex      = "flex"
	TierPriority  = "priority"
	TierUltrafast = "ultrafast"
)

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
	id := url.PathEscape(author) + "/" + url.PathEscape(slug)

	err := c.get(ctx, "/models/"+id+"/endpoints", &out)
	if err != nil {
		return nil, err
	}

	c.markOptIn(ctx, id, out.Endpoints)

	seen := map[string]bool{}

	return slices.DeleteFunc(out.Endpoints, func(e Endpoint) bool {
		again := seen[e.Tag]
		seen[e.Tag] = true

		return again
	}), nil
}

// markOptIn finds the tiers that have to be asked for: ultrafast always, the others unless several providers serve the
// model and its weights are open. That is asked only when it decides, and without an answer nothing is marked.
func (c Client) markOptIn(ctx context.Context, id string, endpoints []Endpoint) {
	var (
		others    bool
		providers = map[string]bool{}
	)

	for i := range endpoints {
		e := &endpoints[i]
		providers[e.Slug()] = true
		e.OptIn = e.Tier == TierUltrafast
		others = others || e.Tier == TierFlex || e.Tier == TierPriority
	}

	if !others {
		return
	}

	if len(providers) > 1 {
		var model struct {
			Open *bool `json:"is_open_weight"` //nolint:tagliatelle // OpenRouter's name
		}

		err := c.get(ctx, "/model/"+id, &model)
		if err != nil || model.Open == nil || *model.Open {
			return
		}
	}

	for i := range endpoints {
		endpoints[i].OptIn = endpoints[i].Tier != ""
	}
}

// BaseModel is the model id without a routing variant, which PiG adds and OpenRouter's lists do not have.
func BaseModel(id string) string {
	return strings.TrimSuffix(strings.TrimSuffix(id, ":nitro"), ":floor")
}

// ZDR is the endpoints that a request for zero data retention may reach. The value is false for one with Safety
// Retention, which may keep prompts to look for abuse and is reached unless the account forbids it.
type ZDR map[string]bool

// Of reports whether e has zero data retention, or else Safety Retention.
func (z ZDR) Of(e *Endpoint) (zero, safety bool) {
	zero, listed := z[zdrKey(e.ModelID, e.Tag)]

	return zero, listed && !zero
}

// ZDR reads the endpoints that a request for zero data retention may reach, of every model: about 1 MiB.
func (c Client) ZDR(ctx context.Context) (ZDR, error) {
	var list []struct {
		ModelID string `json:"model_id"` //nolint:tagliatelle // OpenRouter's name
		Tag     string `json:"tag"`
		Safety  bool   `json:"safety_retention"` //nolint:tagliatelle // OpenRouter's name
	}

	err := c.get(ctx, "/endpoints/zdr", &list)
	if err != nil {
		return nil, err
	}

	out := make(ZDR, len(list))
	for _, e := range list {
		out[zdrKey(e.ModelID, e.Tag)] = !e.Safety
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
