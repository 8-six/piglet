package page

import (
	"fmt"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

// Widths of the figures of a provider's row.
const (
	priceCells   = 15
	contextCells = 9
	uptimeCells  = 8
)

// columnNames names the figures over the list.
func (p *Page) columnNames(width int) string {
	names := fmt.Sprintf("%*s%*s%*s", priceCells, "in/out per 1M", contextCells, "context", uptimeCells, "uptime")

	switch {
	case p.Model == "":
		names = "country"
	case p.stacked():
		return p.Paint.Do(rowtext.TokenDim, rowtext.Cut("    price, context, uptime", width))
	default:
	}

	return p.Paint.Do(rowtext.TokenDim, fmt.Sprintf("%*s", width, names))
}

// stacked reports that a row has no room for the figures beside the name, so they stand under it.
func (p *Page) stacked() bool { return p.width < wideCells }

// routeItem is one provider: whether it answered last, the name, what the rule makes of it, and the figures.
func (p *Page) routeItem(r *routing.Route, width int) item {
	mark := strings.Repeat(" ", cursorCells)
	if p.answeredLast(r) {
		mark = icon.Current.Lead()
	}

	state, stateToken := routeState(r)
	nameToken := rowtext.TokenText

	if r.Out != "" {
		nameToken = rowtext.TokenDim
	}

	figures := p.figures(r)
	room := width - cursorCells

	if !p.stacked() || p.Model == "" {
		room -= rowtext.Visible(figures) + 1
	}

	name := rowtext.Cut(title(r), max(room-len(state)-gapCells, 1))
	state = strings.Repeat(" ", gapCells) + state

	if p.stacked() && p.Model != "" {
		under := strings.Repeat(" ", cursorCells) + rowtext.Cut(strings.Join(strings.Fields(figures), " "), room)

		return item{
			{{rowtext.TokenAccent, mark}, {nameToken, name}, {stateToken, state}},
			{{rowtext.TokenDim, under}},
		}
	}

	gap := strings.Repeat(" ", max(room-rowtext.Visible(name)-len(state), 0)+1)

	return item{{
		{rowtext.TokenAccent, mark}, {nameToken, name}, {stateToken, state}, {rowtext.TokenDim, gap + figures},
	}}
}

// routeState is what the row says of a provider after its name.
func routeState(r *routing.Route) (state, token string) {
	health := healthWord(r)

	switch {
	case r.Out != "":
		return r.Out, rowtext.TokenDim
	case r.Place > 0 && health != "":
		return fmt.Sprintf("preferred %d, %s", r.Place, health), rowtext.TokenWarning
	case r.Place > 0:
		return fmt.Sprintf("preferred %d", r.Place), rowtext.TokenAccent
	default:
		return health, rowtext.TokenWarning
	}
}

// healthWord is a word for a provider in trouble, "" for the others.
func healthWord(r *routing.Route) string {
	words := map[routing.Health]string{routing.Degraded: "degraded", routing.Down: "failing"}

	return words[r.Health()]
}

// answeredLast reports whether the provider wrote the last reply.
func (p *Page) answeredLast(r *routing.Route) bool {
	last := p.View().Last

	return last != nil && last.Provider == r.Provider && last.Model != "" && p.Model != ""
}

// figures are the right columns of a row: the price in and out, the context and the uptime, or the country in a list
// of every provider.
func (p *Page) figures(r *routing.Route) string {
	if p.Model == "" {
		view := p.View()

		return view.Country(r.Slug())
	}

	price := ""

	in, known := api.PerMillion(r.Price.Prompt)
	if out, both := api.PerMillion(r.Price.Completion); known && both {
		price = dollars(in) + "/" + dollars(out)
		if in == 0 && out == 0 {
			price = "free"
		}
	}

	uptime := ""
	if r.Uptime != nil {
		uptime = fmt.Sprintf("%.0f%%", *r.Uptime)
	}

	return fmt.Sprintf("%*s%*s%*s", priceCells, price, contextCells, rowtext.Count(r.Context), uptimeCells, uptime)
}

// routeNote is the line under the list about the focused provider.
func (p *Page) routeNote(r *routing.Route) string {
	view := p.View()
	last, speed := word(p.answeredLast(r), "answered last", ""), ""

	if r.Throughput != nil {
		speed = fmt.Sprintf("%.0f tok/s", r.Throughput.P50)
	}

	return facts(last, p.privacy(r), places(&view, r.Slug()), amount(r.Price.CacheRead, "cached"), speed)
}
