// Package page is the OpenRouter screen: the providers of a model, the routing rules and the account.
package page

import (
	"slices"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/advice"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

// Page is the state of the screen. It is not safe for concurrent use.
type Page struct {
	// Paint colours text, and Band draws the focused row. Both may be nil.
	Paint rowtext.Paint
	Band  func(text string) string
	// Model is the OpenRouter id the screen is about and Name how it reads. Without a model it is about every provider.
	Model, Name string
	// Settings are the rules, and Save writes the rule of a model, or of all for "", and returns them as saved.
	Settings routing.Settings
	Save     func(model string, rule routing.Rule) (routing.Settings, error)
	// View is what is known now.
	View func() api.View
	// Height is the terminal's rows, 0 when unknown.
	Height func() int

	tab    int
	at     [tabCount]int // the focused row of each tab
	filter string

	opened  string // the tag of the provider whose page is open
	action  int    // the focused row of that page
	all     bool   // changes apply to every model
	editing *string
	problem string // why the last change was not saved

	width int         // the cells of a row in the last frame
	hits  map[int]int // the list index of each drawn row
	spans [tabCount][2]int
}

// The tabs.
const (
	tabProviders = iota
	tabRouting
	tabAccount
	tabCount
)

func tabNames() [tabCount]string { return [tabCount]string{"Providers", "Routing", "Account"} }

// Key is a key the page acts on.
type Key int

// The keys. Text comes with what was typed.
const (
	None Key = iota
	Up
	Down
	Left
	Right
	Home
	End
	PageUp
	PageDown
	Enter
	Backspace
	Delete
	Escape
	Text
)

// Show opens the tab called name, in lower case, and leaves the page as it is for any other name.
func (p *Page) Show(name string) {
	for i, tab := range tabNames() {
		if strings.ToLower(tab) == name {
			p.tab = i
		}
	}
}

// Press applies a key, typed being the text of a Text, and reports whether the screen closes.
func (p *Page) Press(key Key, typed string) (closes bool) {
	p.problem = ""

	switch {
	case p.editing != nil:
		p.editPrice(key, typed)
	case p.opened != "":
		p.pressProvider(key, typed)
	default:
		return p.pressTab(key, typed)
	}

	return false
}

// Click acts on the cell at row and column of the last frame: a tab opens, and a row takes the focus. A second click on
// it, or one click on a row of a provider's page, acts as enter.
func (p *Page) Click(row, column, count int) {
	if row == tabsRow && p.opened == "" {
		for i, span := range p.spans {
			if column >= span[0] && column < span[1] {
				p.tab, p.editing = i, nil
			}
		}

		return
	}

	index, ok := p.hits[row]
	if !ok || p.editing != nil {
		return
	}

	at := &p.at[p.tab]
	if p.opened != "" {
		at = &p.action
	}

	again := *at == index && count > 1
	*at = index

	if again || p.opened != "" {
		p.Press(Enter, "")
	}
}

// Wheel moves the focus by one row, down for a positive delta.
func (p *Page) Wheel(delta int) {
	switch {
	case delta > 0:
		p.Press(Down, "")
	case delta < 0:
		p.Press(Up, "")
	default:
	}
}

func (p *Page) pressTab(key Key, typed string) (closes bool) {
	switch key { //nolint:exhaustive // the others move, act or do nothing
	case Escape:
		if p.tab == tabProviders && p.filter != "" {
			p.filter, p.at[p.tab] = "", 0

			return false
		}

		return true
	case Left:
		p.tab = (p.tab + tabCount - 1) % tabCount
	case Right:
		p.tab = (p.tab + 1) % tabCount
	case Enter:
		p.enter()
	case Backspace, Text, Delete:
		p.write(key, typed)
	default:
		p.at[p.tab] = step(key, p.at[p.tab], p.rows(), p.page())
	}

	return false
}

// enter opens the focused provider or changes the focused rule.
func (p *Page) enter() {
	switch p.tab {
	case tabProviders:
		if routes := p.shown(); len(routes) > 0 {
			p.opened, p.action = routes[min(p.at[p.tab], len(routes)-1)].Tag, actionPrefer
		}
	case tabRouting:
		p.act(p.at[p.tab])
	default:
	}
}

// write edits the filter, or clears the focused rule.
func (p *Page) write(key Key, typed string) {
	switch {
	case p.tab == tabRouting && key != Text:
		p.clear(p.at[p.tab])
	case p.tab == tabRouting && typed == " ":
		p.act(p.at[p.tab])
	case p.tab != tabProviders || key == Delete:
	case key == Text:
		p.filter += typed
		p.at[p.tab] = 0
	case p.filter != "":
		runes := []rune(p.filter)
		p.filter, p.at[p.tab] = string(runes[:len(runes)-1]), 0
	default:
	}
}

// rows is the length of the open tab's list.
func (p *Page) rows() int {
	switch p.tab {
	case tabProviders:
		return len(p.shown())
	case tabRouting:
		return ruleCount
	default:
		return max(len(p.accountRows())-p.page(), 0) + 1
	}
}

const (
	mostRows  = 12
	leastRows = 4
	// aroundRows are the terminal's rows that the list cannot have: the frame, the rows around the list and a composer.
	aroundRows = 18
)

// page is how many rows of a list show at once. It depends on the terminal alone, so the frame keeps its size.
func (p *Page) page() int {
	height := 0
	if p.Height != nil {
		height = p.Height()
	}

	if height <= 0 {
		return mostRows
	}

	return min(max(height-aroundRows, leastRows), mostRows)
}

// step is where key moves the focus at in a list of total rows, page of them shown.
func step(key Key, at, total, page int) int {
	switch key { //nolint:exhaustive // the others do not move
	case Up:
		at--
	case Down:
		at++
	case PageUp:
		at -= page
	case PageDown:
		at += page
	case Home:
		at = 0
	case End:
		at = total - 1
	default:
	}

	return max(min(at, total-1), 0)
}

// routes are the providers of the model under the rules in force.
func (p *Page) routes() []routing.Route {
	view, rule := p.View(), p.rule()

	if p.Model != "" {
		return routing.Routes(&rule, view.Endpoints, view.ZDR)
	}

	endpoints := make([]api.Endpoint, len(view.Providers))
	for i, provider := range view.Providers {
		endpoints[i] = api.Endpoint{Provider: provider.Name, Tag: provider.Slug}
	}

	return routing.Routes(&rule, endpoints, nil)
}

// rule is the rule in force for the model, the account's own demand for zero data retention included.
func (p *Page) rule() routing.Rule { return Effective(&p.Settings, p.View().Key, p.Model) }

// Effective is the rule in force for model with the account's own demand for zero data retention, key being nil when
// the account is not known.
func Effective(settings *routing.Settings, key *api.Key, model string) routing.Rule {
	if model == "" {
		return settings.Routing
	}

	rule := settings.For(model)

	if key != nil && key.Policy.RequiresZDR(model) {
		required := true
		rule.ZDR = &required
	}

	return rule
}

// toAll reports whether changes apply to every model.
func (p *Page) toAll() bool { return p.all || p.Model == "" }

// own is the rule that changes go to.
func (p *Page) own() routing.Rule {
	if p.toAll() {
		return p.Settings.Routing
	}

	return p.Settings.Models[api.BaseModel(p.Model)]
}

// change saves the rule that changes go to after edit.
func (p *Page) change(edit func(*routing.Rule)) {
	rule := p.own()
	rule.Order, rule.Only, rule.Ignore = slices.Clone(rule.Order), slices.Clone(rule.Only), slices.Clone(rule.Ignore)
	edit(&rule)

	model := p.Model
	if p.toAll() {
		model = ""
	}

	saved, err := p.Save(model, rule)
	if err != nil {
		p.problem = err.Error()

		return
	}

	p.Settings = saved
}

// warnings are what the user should know about the routes and the account.
func (p *Page) warnings() []string {
	view, rule := p.View(), p.rule()

	var out []string
	if p.Model != "" {
		out = advice.Routes(p.Name, &rule, p.routes())
	}

	return append(out, advice.Account(view.Key, view.Credits, p.Settings.Low(), p.Model, time.Now())...)
}
