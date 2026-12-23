package page

import (
	"slices"
	"strconv"
	"strings"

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
}

// ruleRows are the rows of the Routing tab. An inherited value shows dim.
func (p *Page) ruleRows() [ruleCount]ruleRow {
	own, now := p.own(), p.inForce()

	return [ruleCount]ruleRow{
		ruleScope: {
			"Applies to", p.scopeName(), "A rule for this model goes over the one for all models.", true,
		},
		ruleOrder: {
			"Prefer", p.names(now.Order, "none"), "Tried first, in this order. Choose them in Providers.",
			len(own.Order) > 0,
		},
		ruleOnly: {
			"Use only", p.names(now.Only, "any provider"), "No other provider may answer. Choose them in Providers.",
			len(own.Only) > 0,
		},
		ruleIgnore: {
			"Block", p.names(now.Ignore, "none"), "Never used. Choose them in Providers.", len(own.Ignore) > 0,
		},
		ruleFallbacks: {
			"Fallback", word(yes(now.AllowFallbacks, true), "allowed", "not allowed"),
			"Whether others may answer when the preferred ones cannot.", own.AllowFallbacks != nil,
		},
		ruleZDR: {
			"Zero data retention", word(yes(now.ZDR, false), "required", "not required"),
			"Use only providers that keep no prompts.", own.ZDR != nil,
		},
		ruleData: {
			"Data collection", word(now.DataCollection != routing.Deny, "allowed", "denied"),
			"Whether a provider may store prompts and train on them.", own.DataCollection != "",
		},
		ruleSort: {
			"Sort by", sortWord(&now), "What to put first when no provider is preferred.", len(own.Sort) > 0,
		},
		rulePrompt: {
			"Highest input price", p.priceWord(rulePrompt, now.MaxPrice), "In USD per million tokens.",
			priceOf(rulePrompt, own.MaxPrice) != nil,
		},
		ruleCompletion: {
			"Highest output price", p.priceWord(ruleCompletion, now.MaxPrice), "In USD per million tokens.",
			priceOf(ruleCompletion, own.MaxPrice) != nil,
		},
		ruleQuantization: {
			"Precision", precisionWord(now.Quantizations), "A limit also leaves out providers that do not say theirs.",
			len(own.Quantizations) > 0,
		},
		ruleParameters: {
			"All parameters", word(yes(now.RequireParameters, false), "required", "not required"),
			"Use only providers that support every parameter of a request.", own.RequireParameters != nil,
		},
		ruleClear: {"Clear these rules", "", "Removes every rule for " + p.scopeName() + ".", true},
	}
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

		for _, provider := range view.Providers {
			if slug, variant, _ := strings.Cut(name, "/"); slug == provider.Slug {
				out[i] = strings.TrimSpace(provider.Name + " " + variant)
			}
		}
	}

	return strings.Join(out, ", ")
}

func priceOf(row int, price *routing.MaxPrice) *float64 {
	switch {
	case price == nil:
		return nil
	case row == rulePrompt:
		return price.Prompt
	default:
		return price.Completion
	}
}

func (p *Page) priceWord(row int, price *routing.MaxPrice) string {
	if p.editing != nil && p.at[tabRouting] == row {
		return "$" + *p.editing + "▏"
	}

	limit := priceOf(row, price)
	if limit == nil {
		return "any"
	}

	return "$" + strconv.FormatFloat(*limit, 'f', -1, 64)
}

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
//
//nolint:revive // now is the value in force
func (p *Page) turnZDR(own *bool, now bool) {
	if key := p.View().Key; now && own == nil && !p.toAll() && key != nil && key.Policy.RequiresZDR(p.Model) {
		p.problem = "Your OpenRouter account requires it."

		return
	}

	p.change(func(r *routing.Rule) { r.ZDR = turn(own, now) })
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

func setPrice(r *routing.Rule, row int, limit *float64) {
	price := routing.MaxPrice{}
	if r.MaxPrice != nil {
		price = *r.MaxPrice
	}

	if row == rulePrompt {
		price.Prompt = limit
	} else {
		price.Completion = limit
	}

	r.MaxPrice = &price
	if price.Prompt == nil && price.Completion == nil &&
		len(price.Image)+len(price.Audio)+len(price.Request) == 0 {
		r.MaxPrice = nil
	}
}

// startPrice edits a price, limit being the one set.
func (p *Page) startPrice(limit *float64) {
	text := ""
	if limit != nil {
		text = strconv.FormatFloat(*limit, 'f', -1, 64)
	}

	p.editing = &text
}

// editPrice handles a key while a price is typed.
func (p *Page) editPrice(key Key, typed string) {
	switch key { //nolint:exhaustive // the others do nothing in the field
	case Escape:
		p.editing = nil
	case Backspace:
		if n := len(*p.editing); n > 0 {
			*p.editing = (*p.editing)[:n-1]
		}
	case Text:
		if strings.Trim(typed, "0123456789.") == "" {
			*p.editing += typed
		}
	case Enter:
		row, text := p.at[tabRouting], *p.editing
		if text == "" {
			p.editing = nil
			p.clear(row)

			return
		}

		limit, err := strconv.ParseFloat(text, 64)
		if err != nil {
			p.problem = "Type a price such as 0.5."

			return
		}

		p.editing = nil
		p.change(func(r *routing.Rule) { setPrice(r, row, &limit) })
	default:
	}
}
