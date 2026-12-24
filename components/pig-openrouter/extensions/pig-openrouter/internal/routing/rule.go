// Package routing has the user's rules for the providers OpenRouter may use, and says which providers pass them.
package routing

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Rule is OpenRouter's provider object: it is saved and sent under the same names. A nil or empty field says nothing.
//
//nolint:tagliatelle // OpenRouter's names
type Rule struct {
	// Order are the providers to try first, in order; Only the ones allowed; Ignore the ones blocked. A name is a slug
	// or the start of an endpoint's tag.
	Order  []string `json:"order,omitempty"`
	Only   []string `json:"only,omitempty"`
	Ignore []string `json:"ignore,omitempty"`

	AllowFallbacks    *bool  `json:"allow_fallbacks,omitempty"`
	RequireParameters *bool  `json:"require_parameters,omitempty"`
	ZDR               *bool  `json:"zdr,omitempty"`
	DataCollection    string `json:"data_collection,omitempty"`

	Quantizations []string  `json:"quantizations,omitempty"`
	MaxPrice      *MaxPrice `json:"max_price,omitempty"`

	// The page has no row for the fields below; they are kept and sent.
	Sort          json.RawMessage `json:"sort,omitempty"`
	MinThroughput json.RawMessage `json:"preferred_min_throughput,omitempty"`
	MaxLatency    json.RawMessage `json:"preferred_max_latency,omitempty"`
	TEE           *bool           `json:"tee,omitempty"`
	Distillable   *bool           `json:"enforce_distillable_text,omitempty"`
	Options       json.RawMessage `json:"options,omitempty"`
}

// MaxPrice is the most to pay, in USD per million tokens; nil is no limit.
type MaxPrice struct {
	Prompt     *float64 `json:"prompt,omitempty"`
	Completion *float64 `json:"completion,omitempty"`

	Image   json.RawMessage `json:"image,omitempty"`
	Audio   json.RawMessage `json:"audio,omitempty"`
	Request json.RawMessage `json:"request,omitempty"`
}

// UnmarshalJSON takes the prices as numbers or as text: OpenRouter documents both.
func (p *MaxPrice) UnmarshalJSON(data []byte) error {
	type plain MaxPrice

	raw := struct {
		*plain

		Prompt     json.Number `json:"prompt"`
		Completion json.Number `json:"completion"`
	}{plain: (*plain)(p)}

	err := json.Unmarshal(data, &raw)
	if err != nil {
		return fmt.Errorf("max_price: %w", err)
	}

	p.Prompt, p.Completion = amount(raw.Prompt), amount(raw.Completion)

	return nil
}

func amount(text json.Number) *float64 {
	value, err := text.Float64()
	if err != nil { // no price
		return nil
	}

	return &value
}

// over is the price limits of p with those of top over them.
func (p *MaxPrice) over(top *MaxPrice) *MaxPrice {
	if p == nil || top == nil {
		return cmp.Or(top, p)
	}

	out := *p

	pick(&out.Prompt, top.Prompt, top.Prompt != nil)
	pick(&out.Completion, top.Completion, top.Completion != nil)
	pick(&out.Image, top.Image, len(top.Image) > 0)
	pick(&out.Audio, top.Audio, len(top.Audio) > 0)
	pick(&out.Request, top.Request, len(top.Request) > 0)

	return &out
}

// Values of the text fields.
const (
	Deny  = "deny"
	Allow = "allow"
)

// Sorts are the orders a rule can ask for, "" being OpenRouter's own.
func Sorts() []string { return []string{"", "price", "throughput", "latency"} }

// SortName is the order of the rule, "" for none and for one that the page cannot show.
func (r *Rule) SortName() string {
	var name string

	_ = json.Unmarshal(r.Sort, &name) // an object leaves the name empty

	return name
}

// SetSort sets the order, or removes it for "".
func (r *Rule) SetSort(name string) {
	r.Sort = nil

	if name != "" {
		r.Sort = json.RawMessage(strconv.Quote(name))
	}
}

// Empty reports a rule that says nothing.
func (r *Rule) Empty() bool { return len(r.Fields()) == 0 }

// Fields is the rule as the members of the request's provider object.
func (r *Rule) Fields() map[string]any {
	out := map[string]any{}

	data, err := json.Marshal(r)
	if err != nil {
		return out // a hand-edited value that is no JSON cannot reach here
	}

	_ = json.Unmarshal(data, &out) // the object just encoded

	return out
}

// ErrImages is a rule on who may see a prompt that the Images API does not know.
var ErrImages = errors.New("OpenRouter's Images API has no rule for a trusted execution environment (tee)")

// ImageFields are the members the Images API knows. The others, on price, precision, parameters and speed, stay out.
func (r *Rule) ImageFields() (map[string]any, error) {
	if r.TEE != nil && *r.TEE {
		return nil, ErrImages
	}

	out := r.Fields()
	maps.DeleteFunc(out, func(name string, _ any) bool {
		return !slices.Contains([]string{
			"order", "only", "ignore", "sort", "allow_fallbacks", "data_collection", "zdr", "options",
		}, name)
	})

	return out, nil
}

// Over is the rule with top, the one of a model, over it: what top says wins, and what either blocks is blocked.
func (r *Rule) Over(top *Rule) Rule {
	out := *r

	pick(&out.Order, top.Order, len(top.Order) > 0)
	pick(&out.Only, top.Only, len(top.Only) > 0)
	pick(&out.AllowFallbacks, top.AllowFallbacks, top.AllowFallbacks != nil)
	pick(&out.RequireParameters, top.RequireParameters, top.RequireParameters != nil)
	pick(&out.ZDR, top.ZDR, top.ZDR != nil)
	pick(&out.DataCollection, top.DataCollection, top.DataCollection != "")
	pick(&out.Quantizations, top.Quantizations, len(top.Quantizations) > 0)
	pick(&out.Sort, top.Sort, len(top.Sort) > 0)
	pick(&out.MinThroughput, top.MinThroughput, len(top.MinThroughput) > 0)
	pick(&out.MaxLatency, top.MaxLatency, len(top.MaxLatency) > 0)
	pick(&out.TEE, top.TEE, top.TEE != nil)
	pick(&out.Distillable, top.Distillable, top.Distillable != nil)
	pick(&out.Options, top.Options, len(top.Options) > 0)

	out.MaxPrice = r.MaxPrice.over(top.MaxPrice)

	out.Ignore = slices.Clone(r.Ignore)

	for _, name := range top.Ignore {
		if !slices.Contains(out.Ignore, name) {
			out.Ignore = append(out.Ignore, name)
		}
	}

	return out
}

//nolint:revive // says is the condition of the assignment
func pick[T any](to *T, value T, says bool) {
	if says {
		*to = value
	}
}

// Names reports whether list has a name that matches the endpoint's tag.
func Names(list []string, tag string) bool { return Place(list, tag) >= 0 }

// Place is the index of the first name of list that matches the endpoint's tag, -1 for none.
func Place(list []string, tag string) int {
	return slices.IndexFunc(list, func(name string) bool {
		name, tag := slugOf(name), slugOf(tag)

		return tag == name || strings.HasPrefix(tag, name+"/")
	})
}

// slugOf is a name of an endpoint in one spelling: OpenRouter takes /priority and /fast for the same tier.
func slugOf(name string) string {
	name = strings.ToLower(name)
	if provider, fast := strings.CutSuffix(name, "/priority"); fast {
		return provider + "/fast"
	}

	return name
}
