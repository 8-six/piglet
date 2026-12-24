package page

import (
	"fmt"
	"slices"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

// The rows of the Routing tab.
const (
	ruleScope = iota
	ruleOrder
	ruleOnly
	ruleIgnore
	ruleFallbacks
	ruleZDR
	ruleData
	ruleSort
	rulePrompt
	ruleCompletion
	ruleQuantization
	ruleParameters
	ruleClear
	ruleCount
)

// ruleRow is a rule as the tab shows it.
type ruleRow struct {
	label, value, help string
	// set reports that the rule the changes go to says it, and not one it inherits or OpenRouter.
	set bool
	// typing reports that value is being typed.
	typing bool
}

// token is the colour of the value.
func (r *ruleRow) token() string {
	switch {
	case r.typing:
		return tokenField
	case r.set:
		return rowtext.TokenText
	default:
		return rowtext.TokenDim
	}
}

const scopeHelp = "Where changes go. This model's rules win over those for all."

// ruleRows are the rows of the Routing tab. A value from the rules for all models says so.
func (p *Page) ruleRows() [ruleCount]ruleRow {
	own, now := p.own(), p.inForce()

	rows := [ruleCount]ruleRow{
		ruleScope: {label: "Applies to", value: p.scopeName(), help: scopeHelp},
		ruleOrder: {
			label: "Prefer", value: p.names(now.Order, "none"),
			help: "Tried first, in this order. Choose them in Providers.",
		},
		ruleOnly: {
			label: "Use only", value: p.names(now.Only, "any provider"),
			help: "No other provider may answer. Choose them in Providers.",
		},
		ruleIgnore: {
			label: "Block", value: p.names(now.Ignore, "none"), help: "They never answer. Choose them in Providers.",
		},
		ruleFallbacks: {
			label: "Fallback", value: word(yes(now.AllowFallbacks, true), "allowed", "not allowed"),
			help: "Whether others may answer when the preferred ones fail.",
		},
		ruleZDR: {
			label: "Zero data retention", value: word(yes(now.ZDR, false), "required", "not required"),
			help: "Prompts are not kept, except to detect abuse.",
		},
		ruleData: {
			label: "Data collection", value: word(now.DataCollection != routing.Deny, "allowed", "not allowed"),
			help: "Whether a provider may store prompts and train on them.",
		},
		ruleSort: {
			label: "Sort by", value: sortWord(&now), help: "What to try first when you prefer no provider.",
		},
		rulePrompt: {
			label: "Highest input price", value: p.priceWord(rulePrompt, now.MaxPrice), help: priceHelp,
			typing: p.typing(rulePrompt),
		},
		ruleCompletion: {
			label: "Highest output price", value: p.priceWord(ruleCompletion, now.MaxPrice), help: priceHelp,
			typing: p.typing(ruleCompletion),
		},
		ruleQuantization: {
			label: "Precision", value: precisionWord(now.Quantizations),
			help: "Fewer bits cost less but are less exact.",
		},
		ruleParameters: {
			label: "All parameters", value: word(yes(now.RequireParameters, false), "required", "not required"),
			help: "Use only providers that support every parameter sent.",
		},
		ruleClear: {label: "Clear these rules", help: "Removes every rule for " + p.scopeName() + "."},
	}

	p.markRules(&rows, &own)

	return rows
}

// markRules says of each row whether own sets it, and of an inherited value where it comes from.
func (p *Page) markRules(rows *[ruleCount]ruleRow, own *routing.Rule) {
	set, all := setRules(own), setRules(&p.Settings.Routing)

	for i := range rows {
		rows[i].set = set[i]

		if all[i] && !set[i] && !p.toAll() {
			rows[i].value += ", from all models"
		}
	}

	if p.accountZDR(own.ZDR) {
		rows[ruleZDR].value = "required by your account"
	}
}

// setRules reports for each row whether rule says something about it. Two rows are no rule and always show as set.
func setRules(rule *routing.Rule) [ruleCount]bool {
	return [ruleCount]bool{
		ruleScope: true, ruleOrder: len(rule.Order) > 0, ruleOnly: len(rule.Only) > 0, ruleIgnore: len(rule.Ignore) > 0,
		ruleFallbacks: rule.AllowFallbacks != nil, ruleZDR: rule.ZDR != nil, ruleData: rule.DataCollection != "",
		ruleSort: len(rule.Sort) > 0, rulePrompt: priceOf(rulePrompt, rule.MaxPrice) != nil,
		ruleCompletion:   priceOf(ruleCompletion, rule.MaxPrice) != nil,
		ruleQuantization: len(rule.Quantizations) > 0, ruleParameters: rule.RequireParameters != nil, ruleClear: true,
	}
}

// drawRules draws the rules, each value beside its label or, in a narrow screen, under it.
func (p *Page) drawRules(out []string, rows []ruleRow, width int) []string {
	const labels = 22

	items := make([]item, len(rows))

	for i := range rows {
		row := &rows[i]
		room := width - barCells - cursorCells

		if p.stacked() {
			items[i] = item{
				{{rowtext.TokenMuted, row.label}},
				{{rowtext.TokenDim, strings.Repeat(" ", cursorCells)}, {row.token(), rowtext.Cut(row.value, room-cursorCells)}},
			}

			continue
		}

		items[i] = item{{
			{rowtext.TokenMuted, fmt.Sprintf("%-*s", labels, row.label)}, {row.token(), rowtext.Cut(row.value, room-labels)},
		}}
	}

	return p.drawList(out, items, p.at[tabRouting], p.bodyRows(), width)
}

// inForce is the rule that applies where the changes go.
func (p *Page) inForce() routing.Rule {
	if p.toAll() {
		return p.Settings.Routing
	}

	return p.rule()
}

func (p *Page) scopeName() string { return word(p.toAll(), "all models", "this model") }

//nolint:revive // which is the value to put in words
func word(which bool, yes, no string) string {
	if which {
		return yes
	}

	return no
}

func yes(v *bool, unset bool) bool {
	if v == nil {
		return unset
	}

	return *v
}

func sortWord(r *routing.Rule) string {
	switch name := r.SortName(); {
	case name == "price":
		return "lowest price"
	case name == "throughput":
		return "most tokens per second"
	case name == "latency":
		return "shortest wait for the first token"
	case name != "":
		return name
	case len(r.Sort) > 0:
		return "set in the file"
	default:
		return "OpenRouter's choice"
	}
}

// names are the providers of a list by their names, or empty.
func (p *Page) names(list []string, empty string) string {
	if len(list) == 0 {
		return empty
	}

	view := p.View()
	out := make([]string, len(list))

	for i, name := range list {
		out[i] = name

		if at := slices.IndexFunc(view.Endpoints, func(e api.Endpoint) bool { return e.Slug() == name }); at >= 0 {
			out[i] = view.Endpoints[at].Provider

			continue
		}

		for _, provider := range view.Providers {
			if slug, variant, _ := strings.Cut(name, "/"); slug == provider.Slug {
				out[i] = strings.TrimSpace(provider.Name + " " + variant)
			}
		}
	}

	return strings.Join(out, ", ")
}

// typing reports whether the price at row is being typed.
// precision is a choice of quantizations.
type precision struct {
	name string
	list []string
}

func precisions() []precision {
	full := []string{"fp16", "bf16", "fp32"}

	return []precision{
		{"any", nil},
		{"8 bits or more", append([]string{"int8", "fp8", "mxfp8"}, full...)},
		{"16 bits or more", full},
	}
}

func precisionWord(list []string) string {
	for _, p := range precisions() {
		if slices.Equal(p.list, list) || len(p.list)+len(list) == 0 {
			return p.name
		}
	}

	return strings.Join(list, ", ")
}

// act changes the rule at row, or goes to where it is changed.
func (p *Page) act(row int) {
	now, own := p.inForce(), p.own()

	switch row {
	case ruleScope:
		p.turnScope()
	case ruleOrder, ruleOnly, ruleIgnore:
		p.tab = tabProviders
	case ruleFallbacks:
		p.change(func(r *routing.Rule) { r.AllowFallbacks = turn(own.AllowFallbacks, yes(now.AllowFallbacks, true)) })
	case ruleZDR:
		p.turnZDR(own.ZDR, yes(now.ZDR, false))
	case ruleData:
		p.change(func(r *routing.Rule) { r.DataCollection = turnData(own.DataCollection, now.DataCollection) })
	case ruleSort:
		p.change(func(r *routing.Rule) { r.SetSort(after(routing.Sorts(), own.SortName())) })
	case rulePrompt, ruleCompletion:
		p.startPrice(priceOf(row, own.MaxPrice))
	case ruleQuantization:
		p.change(func(r *routing.Rule) { r.Quantizations = afterPrecision(own.Quantizations) })
	case ruleParameters:
		p.change(func(r *routing.Rule) {
			r.RequireParameters = turn(own.RequireParameters, yes(now.RequireParameters, false))
		})
	case ruleClear:
		p.change(func(r *routing.Rule) { *r = routing.Rule{} })
	default:
	}
}

func (p *Page) turnScope() {
	if p.Model == "" {
		p.problem = "Choose an OpenRouter model to give it rules of its own."

		return
	}

	p.all = !p.all
}

// turnZDR changes the rule for zero data retention, which cannot be looser than the account's.
func (p *Page) turnZDR(own *bool, now bool) {
	if p.accountZDR(own) {
		p.problem = "Your OpenRouter account requires it."

		return
	}

	p.change(func(r *routing.Rule) { r.ZDR = turn(own, now) })
}

// accountZDR reports that the account itself requires zero data retention for the model, own being its rule.
func (p *Page) accountZDR(own *bool) bool {
	key := p.View().Key

	return own == nil && !p.toAll() && key != nil && key.Policy.RequiresZDR(p.Model)
}

// turn is the next state of a yes or no: the opposite of the value in force, and from there back to unset.
func turn(own *bool, now bool) *bool {
	if own != nil {
		return nil
	}

	now = !now

	return &now
}

func turnData(own, now string) string {
	switch {
	case own != "":
		return ""
	case now == routing.Deny:
		return routing.Allow
	default:
		return routing.Deny
	}
}

func after(list []string, now string) string { return list[(slices.Index(list, now)+1)%len(list)] }

func afterPrecision(now []string) []string {
	all := precisions()
	at := slices.IndexFunc(all, func(p precision) bool { return slices.Equal(p.list, now) || len(p.list)+len(now) == 0 })

	return all[(at+1)%len(all)].list
}

// clear removes the rule at row, so that the one for all models or OpenRouter's own applies.
func (p *Page) clear(row int) {
	p.change(func(r *routing.Rule) {
		switch row {
		case ruleOrder:
			r.Order = nil
		case ruleOnly:
			r.Only = nil
		case ruleIgnore:
			r.Ignore = nil
		case ruleFallbacks:
			r.AllowFallbacks = nil
		case ruleZDR:
			r.ZDR = nil
		case ruleData:
			r.DataCollection = ""
		case ruleSort:
			r.Sort = nil
		case rulePrompt, ruleCompletion:
			setPrice(r, row, nil)
		case ruleQuantization:
			r.Quantizations = nil
		case ruleParameters:
			r.RequireParameters = nil
		default:
		}
	})
}

// startPrice edits a price, limit being the one set.
// editPrice handles a key while a price is typed.
// typePrice adds typed to the price, unless that makes it no price.
