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

	helpRow int       // the help line
	keys    []keySpan // and what it shows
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

	if key == Text && p.editing == nil && (p.opened != "" || p.tab != tabProviders) {
		key = p.letter(typed)
	}

	switch {
	case p.editing != nil:
		p.editPrice(key, typed)
	case p.opened != "":
		p.pressProvider(key)
	default:
		return p.pressTab(key, typed)
	}

	return false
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
		move := around
		if p.tab == tabAccount {
			move = step
		}

		p.at[p.tab] = move(key, p.at[p.tab], p.rows(), p.page())
	}

	return false
}

// letter is what a letter does where there is no text field: j, k, g and G move and q goes back, as in every screen.
// Space changes a rule and scrolls the account.
func (p *Page) letter(typed string) Key {
	switch typed {
	case "j":
		return Down
	case "k":
		return Up
	case "g":
		return Home
	case "G":
		return End
	case "q":
		return Escape
	case " ":
		if p.tab == tabAccount && p.opened == "" {
			return PageDown
		}

		return Enter
	default:
		return None
	}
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
		return max(len(p.accountRows())-p.bodyRows(), 0) + 1
	}
}

const (
	mostRows  = 12
	leastRows = 6
	// aroundRows are the terminal's rows that the list leaves free, for the rows around it, the frame and a composer.
	aroundRows = 18
	// frameRows are the rows of the screen that no list may have: the frame, the tabs, the help line and the blanks.
	frameRows = 8
)

// bodyRows are the rows between the tabs and the note.
func (p *Page) bodyRows() int { return headRows + p.sentenceRows() + p.page() }

// page is how many rows of a list show at once. It depends on the terminal alone, so the frame keeps its size.
func (p *Page) page() int {
	height := 0
	if p.Height != nil {
		height = p.Height()
	}

	if height <= 0 {
		return mostRows
	}

	fits := height - frameRows - headRows - p.sentenceRows() - p.sentenceRows() // a warning and a note

	return max(min(max(height-aroundRows, leastRows), mostRows, fits), 1)
}

// around is step in a list, where up and down go on at the other end.
func around(key Key, at, total, page int) int {
	switch {
	case key == Up && at == 0:
		return max(total-1, 0)
	case key == Down && at >= total-1:
		return 0
	default:
		return step(key, at, total, page)
	}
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

// routeWarnings are what the user should know about the routes of the model, the most urgent first.
func (p *Page) routeWarnings() []string {
	if p.Model == "" {
		return nil
	}

	rule := p.rule()

	return advice.Routes("this model", &rule, p.routes())
}

// accountWarnings are what the user should know about the money and the key.
func (p *Page) accountWarnings() []string {
	view := p.View()

	return advice.Account(view.Key, view.Credits, p.Settings.Low(), p.Model, time.Now())
}
