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

const (
	testWidth   = 74
	narrowWidth = 32 // of a terminal of 40 columns
)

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
	p.Save = func(model string, edit func(*routing.Rule)) (routing.Settings, error) {
		saved := routing.Settings{Routing: p.Settings.Routing, Models: map[string]routing.Rule{}}
		maps.Copy(saved.Models, p.Settings.Models)

		if model == "" {
			edit(&saved.Routing)
		} else {
			rule := saved.Models[model]
			edit(&rule)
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
	p.Save = func(string, func(*routing.Rule)) (routing.Settings, error) {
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

// fits fails unless there are want rows of width cells.
func fits(t *testing.T, rows []string, width, want int) {
	t.Helper()

	if len(rows) != want {
		t.Errorf("%d rows, want %d", len(rows), want)
	}

	for _, row := range rows {
		if rowtext.Visible(row) != width {
			t.Errorf("%q is not %d wide", row, width)
		}
	}
}

func TestRender_EveryRowFitsAndTheSizeStays(t *testing.T) {
	t.Parallel()

	for _, width := range []int{testWidth, 62, 61, 50, 32} {
		p, view := testPage(t)
		view.Key = &api.Key{Limit: new(10.0), Remaining: new(0.1), Reset: "monthly"}
		want := len(p.Render(width))

		for tab := range tabCount {
			p.tab = tab

			for at := range ruleCount {
				p.at[tab] = at
				fits(t, p.Render(width), width, want)
			}
		}

		p.tab, p.opened = tabProviders, "beta/turbo"
		p.Settings.Routing.Only = []string{"alpha"}

		for p.action = range actionCount {
			fits(t, p.Render(width), width, want)
		}

		p.opened, view.Endpoints = "", nil
		fits(t, p.Render(width), width, want)
	}
}

func TestRender_FitsTheTerminal(t *testing.T) {
	t.Parallel()

	const title, border = 1, 1 // the title goes into the top border

	for _, width := range []int{testWidth, 32} {
		for height := 20; height < 50; height++ {
			p, _ := testPage(t)
			p.Height = func() int { return height }

			if rows := len(p.Render(width)) - title + 2*border; rows > height {
				t.Errorf("%d rows in a terminal of %d, %d wide", rows, height, width)
			}
		}
	}
}

func TestPress_LettersMoveWhereNothingIsTyped(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	p.Show("routing")

	for _, typed := range []string{"G", "k", "j", "g", "j"} {
		p.Press(Text, typed)
	}

	if p.at[tabRouting] != 1 {
		t.Errorf("the focus is on %d", p.at[tabRouting])
	}

	if !p.Press(Text, "q") {
		t.Error("q does not close")
	}

	p.Show("providers")

	if p.Press(Text, "q") || p.filter != "q" {
		t.Error("q is not typed in the filter")
	}
}

func TestPress_ArrowsGoAroundAndTheWheelStops(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	press(t, p, Up)

	if p.at[tabProviders] != 2 {
		t.Errorf("up from the first row goes to %d", p.at[tabProviders])
	}

	p.Wheel(1)

	if p.at[tabProviders] != 2 {
		t.Error("the wheel goes around")
	}

	press(t, p, Down)

	if p.at[tabProviders] != 0 {
		t.Errorf("down from the last row goes to %d", p.at[tabProviders])
	}
}
