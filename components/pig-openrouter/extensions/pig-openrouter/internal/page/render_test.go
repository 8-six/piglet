package page

import (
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

	contains(t, screen(p), "Model M  2 of 3 providers may answer", "Alpha", "preferred 1", "blocked", "$0.3/$1", "99%",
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
		"No OpenRouter model in use":    func(p *Page, v *api.View) { p.Model, v.Providers = "", nil },
		"All providers":                 func(p *Page, _ *api.View) { p.Model = "" },
		"Beta turbo":                    func(p *Page, _ *api.View) { p.filter = "cache" },
		"Only Beta passes your rules":   func(p *Page, _ *api.View) { p.Settings.Routing.Only = []string{"beta/turbo"} },
		"No provider passes your rules": func(p *Page, _ *api.View) { p.Settings.Routing.Only = []string{"zzz"} },
	} {
		p, view := testPage(t)
		change(p, view)
		contains(t, screen(p), want)
	}
}

func TestWindow_KeepsTheFocusInView(t *testing.T) {
	t.Parallel()

	for at := range 20 {
		if from := window(at, 20, 6); at < from || at >= from+6 || from < 0 || from > 14 {
			t.Errorf("window(%d) = %d", at, from)
		}
	}
}
