package page

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

func contains(t *testing.T, text string, wants ...string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
}

func TestRender_ListsProvidersWithReasons(t *testing.T) {
	t.Parallel()

	p, view := testPage(t)
	p.Settings.Routing = routing.Rule{Ignore: []string{"beta/turbo"}, Order: []string{"alpha"}}
	view.Last = &api.Generation{Provider: "Alpha", Model: "a/m"}

	contains(t, screen(p), "a/m  2 of 3 providers may answer", "Alpha", "preferred 1", "blocked", "$0.3/$1", "99%",
		"zero data retention", "based in US")
}

func TestRender_SaysWhyThereIsNothing(t *testing.T) {
	t.Parallel()

	for want, change := range map[string]func(*Page, *api.View){
		"No provider matches":           func(p *Page, _ *api.View) { p.filter = "zzz" },
		"Reading the providers":         func(_ *Page, v *api.View) { v.Endpoints, v.Reading = nil, true },
		"No providers for this model":   func(_ *Page, v *api.View) { v.Endpoints, v.Err = nil, api.ErrNotFound },
		"The providers could not be":    func(_ *Page, v *api.View) { v.Endpoints, v.Err = nil, api.ErrStatus },
		"Reading is off":                func(p *Page, v *api.View) { v.Endpoints, p.Settings.Read = nil, new(false) },
		"no model in use":               func(p *Page, v *api.View) { p.Model, v.Providers = "", nil },
		"All providers":                 func(p *Page, _ *api.View) { p.Model = "" },
		"Beta turbo":                    func(p *Page, _ *api.View) { p.filter = "cache" },
		"Only Beta may answer":          func(p *Page, _ *api.View) { p.Settings.Routing.Only = []string{"beta/turbo"} },
		"No provider passes your rules": func(p *Page, _ *api.View) { p.Settings.Routing.Only = []string{"zzz"} },
	} {
		p, view := testPage(t)
		change(p, view)
		contains(t, screen(p), want)
	}
}

func TestRender_NamesNoModelWhenNoneIsInUse(t *testing.T) {
	t.Parallel()

	p, view := testPage(t)
	p.Model, view.Providers, view.Err = "", nil, api.ErrNotFound

	text := screen(p)
	contains(t, text, "The providers could not be")

	if strings.Contains(text, "does not list") {
		t.Errorf("a model without a name is called unlisted:\n%s", text)
	}
}

func TestRender_ExplainsAnErrorInWords(t *testing.T) {
	t.Parallel()

	p, view := testPage(t)
	view.Endpoints, view.Err = nil, fmt.Errorf("reach OpenRouter: %w", io.ErrUnexpectedEOF)

	text := screen(p)
	contains(t, text, "OpenRouter did not answer.", "in a minute")

	if strings.Contains(text, "EOF") {
		t.Errorf("the error shows as it is in\n%s", text)
	}
}

func TestRender_MarksTheAccountWithAWarning(t *testing.T) {
	t.Parallel()

	p, view := testPage(t)
	before := screen(p)
	view.Credits = &api.Credits{}

	if after := screen(p); !strings.Contains(after, "Account ▲") || strings.Contains(before, "Account ▲") {
		t.Errorf("no mark in\n%s", after)
	}
}
