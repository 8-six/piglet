package routing

import (
	"cmp"
	"slices"
	"strings"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
)

// Route is an endpoint and what the rule makes of it.
type Route struct {
	api.Endpoint

	// ZDR reports zero data retention. It is false for every route until the list is read.
	ZDR bool
	// Safety reports Safety Retention: prompts may be kept to look for abuse. A rule for zero data retention lets it
	// answer, as OpenRouter does unless the account forbids it, which its API does not say.
	Safety bool
	// Out is why the rule leaves the endpoint out, "" when it may answer.
	Out string
	// Place is its place among the preferred ones from 1, 0 for none.
	Place int
}

// Health is how reliable an endpoint was in the last 30 minutes.
type Health int

// The states of an endpoint, by OpenRouter's own bounds for uptime.
const (
	Healthy Health = iota
	Degraded
	Down
)

const (
	healthyUptime  = 95
	degradedUptime = 80
)

// Health is how reliable the endpoint was in the last 30 minutes.
func (r *Route) Health() Health {
	switch {
	case r.Uptime != nil && *r.Uptime < degradedUptime:
		return Down
	case r.Status < 0, r.Uptime != nil && *r.Uptime < healthyUptime:
		return Degraded
	default:
		return Healthy
	}
}

// Why an endpoint is left out.
const (
	OutBlocked      = "blocked"
	OutNotAllowed   = "not in Use only"
	OutNotPreferred = "not preferred"
	OutRetention    = "may keep prompts"
	OutTier         = "not used by default"
	OutPrice        = "over your price"
	OutQuantization = "low precision"
	OutTools        = "no tools"
)

// Routes says for each endpoint whether rule lets it answer for model, the preferred ones first and those left out
// last. A nil zdr is a list not read yet, which leaves nothing out. Agents send tools, and OpenRouter then skips the
// endpoints without them unless none has them.
func Routes(model string, rule *Rule, endpoints []api.Endpoint, zdr api.ZDR) []Route {
	tools := slices.ContainsFunc(endpoints, func(e api.Endpoint) bool { return e.Tools() })
	out := make([]Route, 0, len(endpoints))

	for _, e := range endpoints {
		r := Route{Endpoint: e, Place: Place(rule.Order, e.Tag) + 1}
		r.ZDR, r.Safety = zdr.Of(&e)

		switch why := rule.leavesOut(&e); {
		case why != "":
			r.Out = why
		case e.OptIn && !rule.optsIn(model, &e):
			r.Out = OutTier
		case zdr != nil && rule.retains(&r):
			r.Out = OutRetention
		case tools && !e.Tools():
			r.Out = OutTools
		default:
		}

		out = append(out, r)
	}

	slices.SortStableFunc(out, func(a, b Route) int { return rank(&a) - rank(&b) })

	return out
}

// Open are the routes that may answer.
func Open(routes []Route) []Route {
	return slices.DeleteFunc(slices.Clone(routes), func(r Route) bool { return r.Out != "" })
}

// leavesOut is why the names, prices and quantizations of the rule leave e out, "" when they do not.
func (r *Rule) leavesOut(e *api.Endpoint) string {
	switch {
	case Names(r.Ignore, e.Tag):
		return OutBlocked
	case len(r.Only) > 0 && !Names(r.Only, e.Tag):
		return OutNotAllowed
	case r.orderOnly() && !Names(r.Order, e.Tag):
		return OutNotPreferred
	case r.MaxPrice.under(&e.Price):
		return OutPrice
	case len(r.Quantizations) > 0 && !r.takes(e.Quantization):
		return OutQuantization
	default:
		return ""
	}
}

// takes reports whether the rule's quantizations have q. As at OpenRouter, fp4 and fp8 stand for their variants too.
func (r *Rule) takes(q string) bool {
	switch q = cmp.Or(q, "unknown"); q {
	case "mxfp4", "nvfp4":
		return slices.Contains(r.Quantizations, q) || slices.Contains(r.Quantizations, "fp4")
	case "mxfp8":
		return slices.Contains(r.Quantizations, q) || slices.Contains(r.Quantizations, "fp8")
	default:
		return slices.Contains(r.Quantizations, q)
	}
}

// retains reports whether r may keep prompts that the rule wants kept nowhere.
func (r *Rule) retains(route *Route) bool {
	return r.ZDR != nil && *r.ZDR && !route.ZDR && !route.Safety
}

// optsIn reports whether a request for model asks for the tier of e: by its full tag in the rule, as the provider's
// name alone does not, or by a routing variant, which an order turns off.
func (r *Rule) optsIn(model string, e *api.Endpoint) bool {
	if hasTag(r.Order, e.Tag) || hasTag(r.Only, e.Tag) {
		return true
	}

	return len(r.Order) == 0 && (e.Tier == api.TierPriority && strings.HasSuffix(model, ":nitro") ||
		e.Tier == api.TierFlex && strings.HasSuffix(model, ":floor"))
}

// hasTag reports whether list has the full tag.
func hasTag(list []string, tag string) bool {
	return slices.ContainsFunc(list, func(name string) bool { return slugOf(name) == slugOf(tag) })
}

// orderOnly reports that nobody but the preferred providers may answer.
func (r *Rule) orderOnly() bool {
	return len(r.Order) > 0 && r.AllowFallbacks != nil && !*r.AllowFallbacks
}

// under reports whether p is lower than price asks.
func (p *MaxPrice) under(price *api.Price) bool {
	return p != nil && (over(price.Prompt, p.Prompt) || over(price.Completion, p.Completion))
}

func over(price string, limit *float64) bool {
	v, ok := api.PerMillion(price)

	return ok && limit != nil && v > *limit
}

func rank(r *Route) int {
	const last, left = 1000, 2000

	switch {
	case r.Out != "":
		return left
	case r.Place > 0:
		return r.Place
	default:
		return last
	}
}
