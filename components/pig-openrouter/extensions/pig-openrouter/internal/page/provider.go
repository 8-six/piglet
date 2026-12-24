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

func (p *Page) pressProvider(key Key) {
	switch key { //nolint:exhaustive // the others move
	case Escape:
		p.opened = ""
	case Enter:
		p.turnProvider()
	default:
		p.action = around(key, p.action, actionCount, actionCount)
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

// providerTitle names the open provider, the model it serves, and what the rules call it.
func (p *Page) providerTitle(width int) string {
	name := p.opened
	if r := p.openRoute(); r != nil {
		name = title(r)
	}

	name = rowtext.Cut(name, width)
	left := width - rowtext.Visible(name)
	model := rowtext.Cut(" for "+p.Model, max(left, 0))

	if p.Model == "" {
		model = ""
	}

	tag := "  " + p.opened
	if rowtext.Visible(model+tag) > left {
		tag = ""
	}

	return p.Paint.Strong(rowtext.TokenText, name) + p.Paint.Do(rowtext.TokenMuted, model) +
		p.Paint.Do(rowtext.TokenDim, tag)
}

// openRoute is the provider whose page is open, nil when the model has it no longer.
func (p *Page) openRoute() *routing.Route {
	routes := p.routes()

	at := slices.IndexFunc(routes, func(r routing.Route) bool { return r.Tag == p.opened })
	if at < 0 {
		return nil
	}

	return &routes[at]
}

// drawProvider draws the facts about the open provider and what can be done with it, scrolled to the focused row.
func (p *Page) drawProvider(out []string, width int) (rows []string, note string) {
	actions := p.actionRows()
	lines := append(p.providerFacts(width-barCells), "")
	first := len(lines)

	for i, row := range actions {
		pieces := []piece{
			{rowtext.TokenMuted, fmt.Sprintf("%-*s", factCells-cursorCells, row.label)}, {row.token(), row.value},
		}
		lines = append(lines, p.drawLine(pieces, true, i == p.action, width-barCells))
	}

	page := p.bodyRows()
	from := max(first+p.action-page+1, 0)
	to := min(from+page, len(lines))

	for i := max(first, from); i < to; i++ {
		p.hits[len(out)+i-from] = i - first
	}

	return append(out, p.scrollbar(lines[from:to], from, len(lines), width)...), actions[p.action].help
}

// The column of the values on a provider's page.
const (
	factCells       = 14
	narrowFactCells = 8
)

// providerFacts are the rows above the actions.
func (p *Page) providerFacts(width int) []string {
	r := p.openRoute()
	if r == nil {
		return []string{p.Paint.Do(rowtext.TokenMuted, rowtext.Cut("It serves this model no longer.", width))}
	}

	view := p.View()
	label, rules := factCells, "Your rules"

	if p.stacked() {
		label, rules = narrowFactCells, "Rules"
	}

	var rows []string

	for _, fact := range [][2]string{
		{"Price", priceFacts(r)},
		{"Limits", facts(count(r.Context, "context"), count(r.MaxOutput, "output"), r.Quantization)},
		{"Health", healthFacts(r)},
		{"Privacy", facts(p.privacy(r), places(&view, r.Slug()))},
		{rules, verdict(r)},
	} {
		if fact[1] == "" {
			continue
		}

		name, value := fact[0], fact[1]
		if p.stacked() {
			value = leading(value, width-label)
		}

		for _, line := range rowtext.Wrap(value, width-label) {
			rows = append(rows, p.Paint.Do(rowtext.TokenMuted, fmt.Sprintf("%-*s", label, name))+
				p.Paint.Do(rowtext.TokenText, line))
			name = ""
		}
	}

	return rows
}

// verdict says whether the provider may answer, and else which rule leaves it out.
func verdict(r *routing.Route) string {
	switch r.Out {
	case "":
		return "it may answer"
	case routing.OutBlocked:
		return "left out: you block it"
	case routing.OutNotAllowed:
		return "left out: it is not one of those you use only"
	case routing.OutNotPreferred:
		return "left out: you do not prefer it, and fallback is not allowed"
	case routing.OutRetention:
		return "left out: it may keep prompts, and you require zero retention"
	case routing.OutPrice:
		return "left out: it costs more than your highest price"
	case routing.OutQuantization:
		return "left out: its precision is too low or not known"
	case routing.OutTier:
		return tierVerdict(r)
	case routing.OutTools:
		return "left out by OpenRouter: it cannot call tools"
	default:
		return "left out: " + r.Out
	}
}

// tierVerdict explains an offer that OpenRouter leaves out until it is asked for by its whole tag.
func tierVerdict(r *routing.Route) string {
	return "left out: OpenRouter uses the " + r.Tier + " tier only when you prefer or allow " + r.Tag +
		" for this model; it has its own price"
}

func (p *Page) privacy(r *routing.Route) string {
	switch {
	case p.Model == "" || p.View().ZDR == nil:
		return ""
	case r.ZDR:
		return "zero data retention"
	case r.Safety:
		return "may keep prompts to detect abuse"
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
		latency = fmt.Sprintf("starts in %.1fs", r.Latency.P50/millis)
	}

	return facts(healthWord(r), uptime, speed, latency)
}

const millis = 1000

// facts joins the ones that are not empty.
func facts(list ...string) string {
	list = slices.DeleteFunc(list, func(s string) bool { return s == "" || s == "unknown" })

	return strings.Join(list, " "+rowtext.GlyphSeparator+" ")
}

// leading drops the last facts until the others fit in width. The first one stays.
func leading(joined string, width int) string {
	for rowtext.Visible(joined) > width {
		at := strings.LastIndex(joined, " "+rowtext.GlyphSeparator+" ")
		if at < 0 {
			break
		}

		joined = joined[:at]
	}

	return joined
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
		actionScope: {label: "Applies to", value: p.scopeName(), help: scopeHelp, set: true},
		actionPrefer: {
			label: "Prefer", value: place, help: "Tried before the others, in the order you add them.",
			set: routing.Names(own.Order, p.opened),
		},
		actionOnly: {
			label: "Use only", value: word(routing.Names(now.Only, p.opened), "yes", "no"),
			help: "Only this provider and others you mark like this may answer.", set: routing.Names(own.Only, p.opened),
		},
		actionBlock: {
			label: "Block", value: word(routing.Names(now.Ignore, p.opened), "yes", "no"), help: "It never answers.",
			set: routing.Names(own.Ignore, p.opened),
		},
	}
}
