package page

import (
	"fmt"
	"slices"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

// The rows of a provider's page that change something.
const (
	actionScope = iota
	actionPrefer
	actionOnly
	actionBlock
	actionCount
)

func (p *Page) pressProvider(key Key, typed string) {
	switch {
	case key == Escape:
		p.opened = ""
	case key == Enter, key == Text && typed == " ":
		p.turnProvider()
	default:
		p.action = step(key, p.action, actionCount, actionCount)
	}
}

// turnProvider puts the open provider on the focused list, or takes it off.
func (p *Page) turnProvider() {
	inherited := p.Settings.Routing
	if p.toAll() {
		inherited = routing.Rule{}
	}

	now := inherited.Over(new(p.own()))

	switch p.action {
	case actionScope:
		p.turnScope()
	case actionPrefer:
		p.turnList(now.Order, inherited.Order, func(r *routing.Rule, list []string) {
			r.Order, r.Ignore = list, p.without(r.Ignore, len(list) > len(now.Order))
		})
	case actionOnly:
		p.turnList(now.Only, inherited.Only, func(r *routing.Rule, list []string) {
			r.Only, r.Ignore = list, p.without(r.Ignore, len(list) > len(now.Only))
		})
	case actionBlock:
		if routing.Names(inherited.Ignore, p.opened) {
			p.problem = inheritedProblem

			return
		}

		p.turnList(p.own().Ignore, nil, func(r *routing.Rule, list []string) {
			added := len(list) > len(r.Ignore)
			r.Ignore, r.Order, r.Only = list, p.without(r.Order, added), p.without(r.Only, added)
		})
	default:
	}
}

const inheritedProblem = "It comes from the rules for all models. Change it there."

// turnList saves the list now with the open provider added, or without it when it is there.
func (p *Page) turnList(now, inherited []string, put func(*routing.Rule, []string)) {
	list := slices.Clone(now)

	if routing.Names(now, p.opened) {
		list = p.without(now, true)

		if len(list) == 0 && len(inherited) > 0 { // an empty list would be the inherited one again
			p.problem = inheritedProblem

			return
		}
	} else {
		list = append(list, p.ruleName())
	}

	p.change(func(r *routing.Rule) { put(r, list) })
}

// without is list less the names of the open provider, or list itself unless remove is set.
//
//nolint:revive // remove is the condition of the change
func (p *Page) without(list []string, remove bool) []string {
	if !remove {
		return list
	}

	return slices.DeleteFunc(slices.Clone(list), func(name string) bool {
		return routing.Names([]string{name}, p.opened)
	})
}

// ruleName is what a rule calls the open provider: the whole tag when the model has more offers of it and the rule is
// for this model alone, else the provider.
func (p *Page) ruleName() string {
	slug, _, _ := strings.Cut(p.opened, "/")
	offers := 0

	for _, e := range p.View().Endpoints {
		if e.Slug() == slug {
			offers++
		}
	}

	if offers > 1 && !p.toAll() {
		return p.opened
	}

	return slug
}

// providerRows are the rows above the actions of the open provider's page.
func (p *Page) providerRows(width int) []string {
	routes := p.routes()

	at := slices.IndexFunc(routes, func(r routing.Route) bool { return r.Tag == p.opened })
	if at < 0 {
		return []string{p.Paint.Do(rowtext.TokenMuted, "This provider is gone.")}
	}

	r := &routes[at]
	view := p.View()
	rows := []string{p.Paint.Strong(rowtext.TokenText, title(r)) + p.Paint.Do(rowtext.TokenDim, "  "+r.Tag), ""}

	verdict := "may answer"
	if r.Out != "" {
		verdict = "left out: " + r.Out
	}

	for _, fact := range [][2]string{
		{"Price", priceFacts(r)},
		{"Limits", facts(count(r.Context, "context"), count(r.MaxOutput, "output"), r.Quantization)},
		{"Health", healthFacts(r)},
		{"Privacy", facts(p.privacy(r), places(&view, r.Slug()))},
		{"Your rules", verdict},
	} {
		if fact[1] != "" {
			rows = append(rows, p.Paint.Do(rowtext.TokenMuted, fmt.Sprintf("%-*s", labelCells, fact[0]))+
				p.Paint.Do(rowtext.TokenText, rowtext.Cut(fact[1], width-labelCells)))
		}
	}

	return append(rows, "")
}

const labelCells = 12

func (p *Page) privacy(r *routing.Route) string {
	switch {
	case p.Model == "" || p.View().ZDR == nil:
		return ""
	case r.ZDR:
		return "zero data retention"
	default:
		return "may keep prompts"
	}
}

func places(view *api.View, slug string) string {
	for _, provider := range view.Providers {
		if provider.Slug != slug {
			continue
		}

		if len(provider.Datacenters) > 0 {
			return "runs in " + strings.Join(provider.Datacenters, ", ")
		}

		if provider.Headquarters != "" {
			return "based in " + provider.Headquarters
		}
	}

	return ""
}

func priceFacts(r *routing.Route) string {
	return facts(amount(r.Price.Prompt, "in"), amount(r.Price.Completion, "out"), amount(r.Price.CacheRead, "cached"),
		amount(r.Price.CacheWrite, "to cache"))
}

func healthFacts(r *routing.Route) string {
	var uptime, speed, latency string

	if r.Uptime != nil {
		uptime = fmt.Sprintf("%.0f%% uptime", *r.Uptime)
	}

	if r.Status < 0 {
		uptime = facts("held back", uptime)
	}

	if r.Throughput != nil {
		speed = fmt.Sprintf("%.0f tok/s", r.Throughput.P50)
	}

	if r.Latency != nil {
		latency = fmt.Sprintf("%.1fs to the first token", r.Latency.P50/millis)
	}

	return facts(uptime, speed, latency)
}

const millis = 1000

// facts joins the ones that are not empty.
func facts(list ...string) string {
	list = slices.DeleteFunc(list, func(s string) bool { return s == "" || s == "unknown" })

	return strings.Join(list, " "+rowtext.GlyphSeparator+" ")
}

func amount(price, what string) string {
	v, ok := api.PerMillion(price)
	if !ok {
		return ""
	}

	return dollars(v) + " " + what
}

// dollars is a price without needless zeros: $3, $0.26, $0.045.
func dollars(v float64) string {
	return "$" + strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.3f", v), "0"), ".")
}

func count(n int, what string) string {
	if n <= 0 {
		return ""
	}

	return rowtext.Count(n) + " " + what
}

// title is the provider with its variant: "DeepInfra turbo".
func title(r *routing.Route) string { return strings.TrimSpace(r.Provider + " " + r.Variant()) }

// actionRows are the rows of the provider's page that change something.
func (p *Page) actionRows() []ruleRow {
	own := p.own()

	now := own
	if !p.toAll() {
		now = p.Settings.Routing.Over(&own)
	}

	place := "no"
	if at := routing.Place(now.Order, p.opened); at >= 0 {
		place = fmt.Sprintf("yes, number %d", at+1)
	}

	return []ruleRow{
		actionScope: {"Applies to", p.scopeName(), "A rule for this model goes over the one for all models.", true},
		actionPrefer: {
			"Prefer", place, "Tried before the others, in the order you add them.", routing.Names(own.Order, p.opened),
		},
		actionOnly: {
			"Use only", word(routing.Names(now.Only, p.opened), "yes", "no"),
			"Providers that are not on this list never answer.", routing.Names(own.Only, p.opened),
		},
		actionBlock: {
			"Block", word(routing.Names(now.Ignore, p.opened), "yes", "no"), "Never used.",
			routing.Names(own.Ignore, p.opened),
		},
	}
}
