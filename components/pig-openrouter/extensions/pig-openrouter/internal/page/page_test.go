package page

import (
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

const testWidth = 74

// testPage is a page of a model with three providers, whose rules are saved in memory.
func testPage(t *testing.T) (*Page, *api.View) {
	t.Helper()

	tools := []string{"tools"}
	view := &api.View{
		Endpoints: []api.Endpoint{
			{
				Provider: "Alpha", Tag: "alpha", ModelID: "a/m", Parameters: tools, Context: 128000, Quantization: "fp8",
				Uptime: new(99.0), Price: api.Price{Prompt: "0.0000003", Completion: "0.000001"},
			},
			{
				Provider: "Beta", Tag: "beta/turbo", ModelID: "a/m", Parameters: tools, Uptime: new(60.0),
				Price: api.Price{Prompt: "0.000002", Completion: "0.000004", CacheRead: "0.0000001"},
			},
			{Provider: "Beta", Tag: "beta", ModelID: "a/m", Parameters: tools},
		},
		ZDR:       api.ZDR{"a/m alpha": true},
		Providers: []api.Provider{{Name: "Alpha", Slug: "alpha", Headquarters: "US"}, {Name: "Beta", Slug: "beta"}},
	}

	p := &Page{Model: "a/m", Name: "Model M", View: func() api.View { return *view }}
	p.Save = func(model string, rule routing.Rule) (routing.Settings, error) {
		saved := routing.Settings{Routing: p.Settings.Routing, Models: map[string]routing.Rule{}}
		maps.Copy(saved.Models, p.Settings.Models)

		if model == "" {
			saved.Routing = rule
		} else {
			saved.Models[model] = rule
		}

		return saved, nil
	}

	return p, view
}

func screen(p *Page) string { return strings.Join(p.Render(testWidth), "\n") }

// press applies keys and fails the test when the screen closes.
func press(t *testing.T, p *Page, keys ...Key) {
	t.Helper()

	for _, key := range keys {
		if p.Press(key, "") {
			t.Fatalf("key %d closed the screen", key)
		}
	}
}

func TestPress_EscapeClearsGoesBackAndCloses(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	p.Press(Text, "beta")

	if len(p.shown()) != 2 {
		t.Fatalf("the filter shows %d", len(p.shown()))
	}

	press(t, p, Backspace, Escape, Enter, Escape)

	if p.filter != "" || p.opened != "" || !p.Press(Escape, "") {
		t.Error("esc did not clear, go back and close in turn")
	}
}

func TestClick_OpensTabsAndRows(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	screen(p)

	row := 0

	for at, index := range p.hits {
		if index == 1 {
			row = at
		}
	}

	p.Click(row, 5, 1)

	if p.at[tabProviders] != 1 || p.opened != "" {
		t.Fatal("one click did not only move the focus")
	}

	p.Click(row, 5, 2)

	if p.opened != "beta/turbo" {
		t.Fatalf("a second click opened %q", p.opened)
	}

	press(t, p, Escape)
	screen(p)
	p.Click(tabsRow, p.spans[tabAccount][0], 1)
	p.Wheel(1)

	if p.tab != tabAccount {
		t.Error("a click did not open the tab")
	}
}

func TestShow_OpensATabByName(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	p.Show("routing")
	p.Show("model")

	if p.tab != tabRouting {
		t.Errorf("tab = %d", p.tab)
	}
}

var errFull = errors.New("disk full")

func TestChange_SaysWhyItWasNotSaved(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	p.Save = func(string, routing.Rule) (routing.Settings, error) {
		return routing.Settings{}, errFull
	}
	p.Show("routing")
	p.at[tabRouting] = ruleZDR
	press(t, p, Enter)

	if !strings.Contains(screen(p), "disk full") {
		t.Error("the screen does not show the problem")
	}
}

func TestEffective_AddsTheAccountsDemand(t *testing.T) {
	t.Parallel()

	key := &api.Key{Policy: api.Policy{ZDR: map[string]bool{"other": true}}}

	if rule := Effective(&routing.Settings{}, key, "a/m"); rule.ZDR == nil || !*rule.ZDR {
		t.Error("the account's demand is not in the rule")
	}

	if rule := Effective(&routing.Settings{}, nil, "a/m"); rule.ZDR != nil {
		t.Error("an unknown account demands something")
	}
}

// fits fails unless there are want rows of at most width cells.
func fits(t *testing.T, rows []string, width, want int) {
	t.Helper()

	if len(rows) != want {
		t.Errorf("%d rows, want %d", len(rows), want)
	}

	for _, row := range rows {
		if rowtext.Visible(row) > width {
			t.Errorf("%q is wider than %d", row, width)
		}
	}
}

func TestRender_EveryRowFitsAndTheSizeStays(t *testing.T) {
	t.Parallel()

	p, view := testPage(t)
	want := len(p.Render(testWidth))

	for _, width := range []int{testWidth, 50, 40} {
		for tab := range tabCount {
			p.tab = tab

			for at := range ruleCount {
				p.at[tab] = at
				fits(t, p.Render(width), width, want)
			}
		}
	}

	view.Endpoints = nil
	p.tab = tabProviders

	if len(p.Render(testWidth)) != want {
		t.Error("the empty list has another size")
	}
}
