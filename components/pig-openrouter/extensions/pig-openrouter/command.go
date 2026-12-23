package pigopenrouter

import (
	"fmt"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/cards"
	"github.com/8-six/piglin/extensions/pig-kit/subcommand"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/page"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

// subcommands are the parts of the screen and the models it can be about.
func (a *app) subcommands() []subcommand.Command {
	return []subcommand.Command{
		{Name: "account", Description: "The balance, usage and limits of your key"},
		{Name: "routing", Description: "The rules for the providers OpenRouter may use"},
		{Name: "model", Description: "The providers of a model", Args: a.modelItems},
	}
}

// modelItems lists the OpenRouter models, without the routing variants.
func (a *app) modelItems() ([]subcommand.Item, error) {
	a.mu.Lock()
	registry := a.models
	a.mu.Unlock()

	all, err := registry.GetModelsOfType(sdk.ModelTypeChat, providerID)
	if err != nil {
		return nil, fmt.Errorf("list the models: %w", err)
	}

	var out []subcommand.Item

	for _, m := range all {
		id, _ := m["id"].(string)
		if id == "" || id != api.BaseModel(id) {
			continue
		}

		name, _ := m["name"].(string)
		out = append(out, subcommand.Item{Value: id, Description: name})
	}

	return out, nil
}

// command is /openrouter.
func (a *app) command(ctx sdk.Context, args string) error {
	name, rest := subcommand.Split(args)
	rest = strings.TrimPrefix(rest, providerID+"/")

	switch name {
	case "", "account", "routing":
	case "model":
		if rest == "" {
			ctx.Notify("Say which model, such as /openrouter model deepseek/deepseek-v3.2.", "warning")

			return nil
		}
	default:
		ctx.Notify("/openrouter has account, routing and model.", "warning")

		return nil
	}

	a.load(ctx)
	a.take(ctx)

	model, title := a.about(ctx, rest)
	a.read(ctx, model)

	p := &page.Page{
		Paint: cards.Painter(ctx), Band: band(ctx), Model: model, Name: title, Settings: a.config(), Save: a.save,
		View: func() api.View { return a.store.View(model) }, Height: ctx.Height,
	}
	p.Show(name)

	if !ctx.HasUI() || ctx.Mode() == "rpc" {
		ctx.Notify(strings.Join(p.Render(width), "\n"), "info")

		return nil
	}

	_, err := ctx.Custom(&screen{page: p, attach: a.attach}, sdk.RemoteOverlayOptions{
		Overlay: true,
		OverlayOptions: &sdk.OverlayOptions{
			Width: sdk.OverlayCells(width), Anchor: "center", Margin: &sdk.OverlayMargin{Left: margin, Right: margin},
		},
	})
	if err != nil {
		return fmt.Errorf("show the OpenRouter screen: %w", err)
	}

	return nil
}

// width is the screen's cells, border excluded: with it, the widest a dialog may be.
const width = 74

// margin is free on each side, as a frontend draws its frame in from the edges: a wider row would wrap in it.
const margin = 4

// about is the model the screen is about and its name: the one asked for, else the one in use. The client becomes the
// one of that model; without a model it is the one of the first that OpenRouter has.
func (a *app) about(ctx sdk.Context, asked string) (model, name string) {
	a.mu.Lock()
	model, name = a.model, a.name
	a.mu.Unlock()

	if asked == "" && model != "" {
		return model, name
	}

	from := asked
	if from == "" {
		all, err := ctx.ModelRegistry().GetModelsOfType(sdk.ModelTypeChat, providerID)
		if err == nil && len(all) > 0 {
			from, _ = all[0]["id"].(string)
		}
	}

	name, client := known(ctx.ModelRegistry(), from)

	a.mu.Lock()
	a.client = client
	a.mu.Unlock()

	if asked == "" {
		return "", ""
	}

	return asked, name
}

// read asks for all the screen shows, unless the settings forbid it.
func (a *app) read(ctx sdk.Context, model string) {
	cfg := a.config()
	if !cfg.Reads() {
		return
	}

	a.store.Watch(func() { a.changed(ctx) })

	if model != "" {
		a.store.ReadModel(model)
	}

	a.store.ReadZDR()
	a.store.ReadProviders()
	a.store.ReadAccount()
}

// attach keeps how to redraw the open screen.
func (a *app) attach(redraw func()) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.redraw = redraw
}

// save writes the rule of model, or of all for "", and puts it in force.
func (a *app) save(model string, rule routing.Rule) (routing.Settings, error) {
	err := routing.SaveRule(a.path, model, rule)
	if err != nil {
		return routing.Settings{}, fmt.Errorf("save the rules: %w", err)
	}

	settings, err := routing.Load(a.path)
	if err != nil {
		return routing.Settings{}, fmt.Errorf("read the rules back: %w", err)
	}

	a.use(settings)

	return settings, nil
}

// band paints the focused row in the theme's band.
func band(ctx sdk.Context) func(string) string {
	if !ctx.HasUI() {
		return nil
	}

	theme := ctx.UITheme()

	return func(text string) string { return theme.Bg("selectedBg", text) }
}
