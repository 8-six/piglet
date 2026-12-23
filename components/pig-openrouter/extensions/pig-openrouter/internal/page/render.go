package page

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

// Title is the first row of the screen.
const Title = "OpenRouter"

const (
	sideCells   = 1 // of padding on each side of the rows
	cursorCells = 2
	gapCells    = 2 // between the parts of a row
	tabsRow     = 2 // under the title and a blank row
	headRows    = 4 // of the providers above the list: the count, a warning, the filter and a blank
	footRows    = 2 // under a list: a blank and the note
)

// Render draws the page in width cells. Every tab has the same number of rows.
func (p *Page) Render(width int) []string {
	inner := max(width-2*sideCells, 1)
	p.hits, p.width = map[int]int{}, inner

	out := []string{p.Paint.Do(rowtext.TokenAccent, Title), "", p.tabLine(), ""}
	first := len(out)

	var note string

	switch {
	case p.opened != "":
		out[tabsRow] = p.Paint.Do(rowtext.TokenMuted, p.Name)
		out = append(out, p.providerRows(inner)...)
		rows := p.actionRows()
		out, note = p.drawRules(out, rows, p.action, len(rows), inner), rows[p.action].help
	case p.tab == tabProviders:
		out, note = p.drawProviders(out, inner)
	case p.tab == tabRouting:
		rows := p.ruleRows()
		out, note = p.drawRules(out, rows[:], p.at[p.tab], p.page()+headRows, inner), rows[p.at[p.tab]].help
	default:
		out = p.drawAccount(out)
	}

	last := first + headRows + p.page()
	for len(out) < last {
		out = append(out, "")
	}

	noteLine := p.Paint.Do(rowtext.TokenMuted, rowtext.Cut(note, inner))
	if p.problem != "" {
		noteLine = p.Paint.Do(rowtext.TokenWarning, rowtext.Cut(icon.Warning.Lead()+p.problem, inner))
	}

	out = append(out, "", noteLine, "", p.help(inner))

	side := strings.Repeat(" ", sideCells)
	for i, row := range out {
		out[i] = side + row + side
	}

	return out
}

// tabLine draws the tabs and keeps their cells for the mouse.
func (p *Page) tabLine() string {
	const gap = 3

	var line strings.Builder // whose writes cannot fail

	at := sideCells

	for i, name := range tabNames() {
		p.spans[i] = [2]int{at, at + len(name)}
		at += len(name) + gap

		if i > 0 {
			_, _ = line.WriteString(strings.Repeat(" ", gap))
		}

		if i == p.tab {
			_, _ = line.WriteString("\x1b[4m" + p.Paint.Strong(rowtext.TokenAccent, name) + "\x1b[24m")
		} else {
			_, _ = line.WriteString(p.Paint.Do(rowtext.TokenMuted, name))
		}
	}

	return line.String()
}

func (p *Page) drawProviders(out []string, width int) (rows []string, note string) {
	all, shown := p.routes(), p.shown()

	field := p.Paint.Do(rowtext.TokenAccent, "> ")
	if p.filter == "" {
		const placeholder = "Type to filter: a name, zdr, cache, fp8, us, <0.5"

		field += p.Paint.Do(rowtext.TokenDim, rowtext.Cut(placeholder, width-cursorCells))
	} else {
		field += p.Paint.Do(rowtext.TokenText, rowtext.Cut(p.filter, width-cursorCells-1)+"▏")
	}

	out = append(out, p.summary(all, width), p.warningLine(width), field, "")

	if len(shown) == 0 {
		return append(out, p.nothing(len(all) > 0, width)...), ""
	}

	at := min(p.at[tabProviders], len(shown)-1)
	from := window(at, len(shown), p.page())

	for i := from; i < min(from+p.page(), len(shown)); i++ {
		p.hits[len(out)] = i
		out = append(out, p.routeRow(&shown[i], i == at, width))
	}

	return out, p.routeNote(&shown[at])
}

// summary says what the list is about and how many providers may answer.
func (p *Page) summary(all []routing.Route, width int) string {
	if p.Model == "" {
		return p.Paint.Strong(rowtext.TokenText, "All providers") +
			p.Paint.Do(rowtext.TokenMuted, "  "+rowtext.Cut("No OpenRouter model in use", max(width-len("All providers  "), 0)))
	}

	text := ""

	if len(all) > 0 {
		text = rowtext.Plural(len(all), "provider")
		if open := len(routing.Open(all)); open < len(all) {
			text = fmt.Sprintf("%d of %d providers may answer", open, len(all))
		}
	}

	name := rowtext.Cut(p.Name, max(width-len(text)-gapCells, 1))

	return p.Paint.Strong(rowtext.TokenText, name) + p.Paint.Do(rowtext.TokenMuted, "  "+text)
}

// warningLine is the first warning, and how many more there are.
func (p *Page) warningLine(width int) string {
	list := p.warnings()
	if len(list) == 0 {
		return ""
	}

	more := ""
	if len(list) > 1 {
		more = fmt.Sprintf(" +%d in Account", len(list)-1)
	}

	text := rowtext.Cut(icon.Warning.Lead()+list[0], width-len(more))

	return p.Paint.Do(rowtext.TokenWarning, text) + p.Paint.Do(rowtext.TokenDim, more)
}

// nothing says why the list is empty. filtered reports that the filter hides providers.
func (p *Page) nothing(filtered bool, width int) []string {
	view := p.View()
	head, hint := "No providers yet", "Choose an OpenRouter model, or type /openrouter and a model."

	switch {
	case filtered:
		head, hint = "No provider matches", "Press esc to clear the filter."
	case view.Reading:
		return []string{p.Paint.Do(rowtext.TokenMuted, "Reading the providers"+rowtext.GlyphEllipsis)}
	case !p.Settings.Reads():
		head, hint = "Reading is off", "Turn on Read providers and account in the OpenRouter settings."
	case errors.Is(view.Err, api.ErrNotFound):
		head, hint = "No providers for this model", "OpenRouter does not list "+p.Model+"."
	case view.Err != nil:
		head, hint = "The providers could not be read", view.Err.Error()+". Close this and open it again."
	default:
	}

	out := []string{p.Paint.Strong(rowtext.TokenText, head)}
	for _, line := range rowtext.Wrap(hint, width) {
		out = append(out, p.Paint.Do(rowtext.TokenMuted, line))
	}

	return out
}

// Widths of the figures of a provider's row.
const (
	priceCells   = 15
	contextCells = 7
	uptimeCells  = 6
	figureCells  = priceCells + contextCells + uptimeCells
	leastName    = 24 // the narrowest name that stands beside the figures
)

// routeRow draws one provider: who answered last, the name, what the rule makes of it, and the figures.
//
//nolint:revive // focus is how the row looks
func (p *Page) routeRow(r *routing.Route, focus bool, width int) string {
	view := p.View()
	mark, dot := "  ", rowtext.TokenAccent

	if view.Last != nil && view.Last.Provider == r.Provider && view.Last.Model != "" && p.Model != "" {
		mark = icon.Current.Lead()
	}

	name, state, token := title(r), "", rowtext.TokenMuted

	switch {
	case r.Out != "":
		state, token = r.Out, rowtext.TokenDim
	case r.Health() != routing.Healthy:
		state, token = word(r.Health() == routing.Down, "failing", "degraded"), rowtext.TokenWarning
	case r.Place > 0:
		state, token = fmt.Sprintf("preferred %d", r.Place), rowtext.TokenAccent
	default:
	}

	figures := p.figures(r, view.Country(r.Slug()))
	if width-figureCells-2*cursorCells < leastName {
		figures = figures[:min(priceCells, len(figures))]
	}

	room := width - 2*cursorCells - rowtext.Visible(figures) - 1
	name = rowtext.Cut(name, max(room-len(state)-gapCells, 1))
	gap := strings.Repeat(" ", max(room-rowtext.Visible(name)-len(state)-gapCells, 0)+1)

	if focus {
		return p.band(icon.Cursor.Lead()+mark+name+"  "+state+gap+figures, width)
	}

	nameToken := rowtext.TokenText
	if r.Out != "" {
		nameToken = rowtext.TokenDim
	}

	return "  " + p.Paint.Do(dot, mark) + p.Paint.Do(nameToken, name) + "  " + p.Paint.Do(token, state) + gap +
		p.Paint.Do(rowtext.TokenDim, figures)
}

// figures are the right columns of a row: the price in and out, the context and the uptime, or the country in a list
// of every provider.
func (p *Page) figures(r *routing.Route, country string) string {
	if p.Model == "" {
		return fmt.Sprintf("%*s", priceCells, country)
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
	speed := ""

	if r.Throughput != nil {
		speed = fmt.Sprintf("%.0f tok/s", r.Throughput.P50)
	}

	return facts(p.privacy(r), places(&view, r.Slug()), amount(r.Price.CacheRead, "cached"), speed)
}

// drawRules draws rows of a label and a value, at most page of them, at being the focused one.
func (p *Page) drawRules(out []string, rows []ruleRow, at, page, width int) []string {
	const labels = 24

	from := window(at, len(rows), page)

	for i := from; i < min(from+page, len(rows)); i++ {
		p.hits[len(out)] = i
		row := rows[i]
		value := rowtext.Cut(row.value, max(width-cursorCells-labels, 1))
		label := fmt.Sprintf("%-*s", labels, row.label)

		if i == at {
			out = append(out, p.band(icon.Cursor.Lead()+label+value, width))

			continue
		}

		token := rowtext.TokenDim
		if row.set {
			token = rowtext.TokenText
		}

		out = append(out, "  "+p.Paint.Do(rowtext.TokenMuted, label)+p.Paint.Do(token, value))
	}

	return out
}

// band draws the focused row across width.
func (p *Page) band(text string, width int) string {
	text += strings.Repeat(" ", max(width-rowtext.Visible(text), 0))
	if p.Band == nil {
		return text
	}

	return p.Band(text)
}

// window is the first row to draw so that at shows among page of total rows.
func window(at, total, page int) int {
	const half = 2

	return max(min(at-page/half, total-page), 0)
}

// hint is a key and what it does.
type hint struct{ key, does string }

// help is the last row. Hints that do not fit go, the last ones first, and esc stays.
func (p *Page) help(width int) string {
	hints, esc := p.hints()
	used := len(esc.key + " " + esc.does)
	sep := " " + rowtext.GlyphBullet + " "

	var out strings.Builder // whose writes cannot fail

	for _, h := range hints {
		cells := rowtext.Visible(h.key + " " + h.does + sep)
		if used+cells > width {
			break
		}

		used += cells

		_, _ = out.WriteString(p.hint(h) + p.Paint.Do(rowtext.TokenDim, sep))
	}

	return out.String() + p.hint(esc)
}

func (p *Page) hint(h hint) string {
	return p.Paint.Strong(rowtext.TokenMuted, h.key) + p.Paint.Do(rowtext.TokenDim, " "+h.does)
}

func (p *Page) hints() (keys []hint, esc hint) {
	const keyEnter, keyEsc = "enter", "esc"

	choose, tabs, closing := hint{"↑/↓", "choose"}, hint{"tab", "next tab"}, hint{keyEsc, "close"}

	switch {
	case p.editing != nil:
		return []hint{{keyEnter, "save"}}, hint{keyEsc, "cancel"}
	case p.opened != "":
		return []hint{choose, {keyEnter, "change"}}, hint{keyEsc, "back"}
	case p.tab == tabProviders && p.filter != "":
		return []hint{choose, {keyEnter, "open"}, tabs}, hint{keyEsc, "clear the filter"}
	case p.tab == tabProviders:
		return []hint{choose, {keyEnter, "open"}, tabs}, closing
	case p.tab == tabRouting:
		return []hint{choose, {keyEnter, "change"}, {"delete", "clear"}, tabs}, closing
	default:
		return []hint{{"↑/↓", "scroll"}, tabs}, closing
	}
}

func until(t *time.Time) string {
	if t == nil {
		return ""
	}

	return "in " + rowtext.Until(time.Now(), t.Unix())
}
