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
	titleRow    = 0
	tabsRow     = 2  // under the title and a blank row
	headRows    = 4  // of the providers above the list: the count, the filter, a blank and the column names
	wideCells   = 60 // from here on a sentence has one row, and a row holds a name beside its figures
)

// Render draws the page in width cells. Every tab has the same number of rows and every row the same cells, as a frame
// may take its size from them.
func (p *Page) Render(width int) []string {
	inner := max(width-2*sideCells, 1)
	p.hits, p.width = map[int]int{}, inner

	out := []string{p.Paint.Do(rowtext.TokenAccent, Title), "", p.tabLine(), p.tabTrack(inner)}
	last := len(out) + p.bodyRows()

	var note string

	switch {
	case p.opened != "":
		out[tabsRow], out[tabsRow+1] = p.providerTitle(inner), ""
		out, note = p.drawProvider(out, inner)
	case p.tab == tabProviders:
		out, note = p.drawProviders(out, inner)
	case p.tab == tabRouting:
		rows := p.ruleRows()
		out, note = p.drawRules(out, rows[:], inner), rows[p.at[p.tab]].help
	default:
		out = p.drawAccount(out, inner)
	}

	for len(out) < last {
		out = append(out, "")
	}

	token := rowtext.TokenMuted
	if p.problem != "" {
		note, token = icon.Warning.Lead()+p.problem, rowtext.TokenWarning
	}

	out = append(append(out, ""), p.sentence(token, note, inner)...)
	out = append(out, "", p.help(inner))
	p.helpRow = len(out) - 1

	side := strings.Repeat(" ", sideCells)
	for i, row := range out {
		out[i] = side + row + strings.Repeat(" ", max(inner-rowtext.Visible(row), 0)) + side
	}

	return out
}

// sentenceRows are the rows kept for a sentence that comes and goes, so that nothing under it moves.
func (p *Page) sentenceRows() int {
	const narrow, wide = 2, 1

	if p.width < wideCells {
		return narrow
	}

	return wide
}

// sentence draws text in the rows kept for one and cuts what does not fit.
func (p *Page) sentence(token, text string, width int) []string {
	rows := p.sentenceRows()

	lines := rowtext.Wrap(text, width)
	if len(lines) > rows {
		lines = append(lines[:rows-1], rowtext.Cut(strings.Join(lines[rows-1:], " "), width))
	}

	for i, line := range lines {
		lines[i] = p.Paint.Do(token, line)
	}

	for len(lines) < rows {
		lines = append(lines, "")
	}

	return lines
}

// tabLine draws the tabs and keeps their cells for the mouse. Account has a mark while it holds a warning.
func (p *Page) tabLine() string {
	gap := 3
	if p.width < wideCells {
		gap = 2
	}

	var line strings.Builder // whose writes cannot fail

	at := sideCells

	for i, name := range tabNames() {
		p.spans[i] = [2]int{at, at + len(name)}
		at += len(name) + gap

		if i > 0 {
			_, _ = line.WriteString(strings.Repeat(" ", gap))
		}

		if i == p.tab {
			_, _ = line.WriteString(p.Paint.Strong(rowtext.TokenAccent, name))
		} else {
			_, _ = line.WriteString(p.Paint.Do(rowtext.TokenMuted, name))
		}
	}

	if len(p.accountWarnings()) > 0 {
		_, _ = line.WriteString(" " + p.Paint.Do(rowtext.TokenWarning, icon.Warning.String()))
	}

	return line.String()
}

// tabTrack is the row under the tabs: a rule, with the open tab's part of it in the accent. Call it after tabLine.
func (p *Page) tabTrack(width int) string {
	from, to := p.spans[p.tab][0]-sideCells, p.spans[p.tab][1]-sideCells

	return p.Paint.Do(rowtext.TokenBorder, strings.Repeat(rowtext.GlyphRule, from)) +
		p.Paint.Do(rowtext.TokenAccent, strings.Repeat(rowtext.GlyphOpenTab, to-from)) +
		p.Paint.Do(rowtext.TokenBorder, strings.Repeat(rowtext.GlyphRule, max(0, width-to)))
}

func (p *Page) drawProviders(out []string, width int) (rows []string, note string) {
	all, shown := p.routes(), p.shown()

	warning := ""
	if list := p.routeWarnings(); len(list) > 0 {
		warning = icon.Warning.Lead() + list[0]
	}

	out = append(out, p.summary(all, width))
	out = append(out, p.sentence(rowtext.TokenWarning, warning, width)...)
	out = append(out, p.filterField(width), "")

	if len(shown) == 0 {
		return append(out, p.nothing(len(all) > 0, width)...), ""
	}

	at := min(p.at[tabProviders], len(shown)-1)
	items := make([]item, len(shown))

	for i := range shown {
		items[i] = p.routeItem(&shown[i], width-barCells-cursorCells)
	}

	out = append(out, p.columnNames(width-barCells))

	return p.drawList(out, items, at, p.page(), width), p.routeNote(&shown[at])
}

// filterField is the filter with its cursor, or what may be typed there.
func (p *Page) filterField(width int) string {
	const pads = 2 // on both sides of the field

	prompt, room := " "+p.Paint.Do(rowtext.TokenAccent, icon.Prompt.Lead()), width-cursorCells-pads

	if p.filter != "" {
		return p.band(bandField, prompt+p.field(rowtext.Cut(p.filter, room)), width)
	}

	placeholder := "Type to filter: a name, zdr, cache, fp8, us, <0.5"
	if p.Model == "" { // which has no offers, so no features or prices
		placeholder = "Type to filter: a name or a country, such as us"
	}

	if rowtext.Visible(placeholder) > room {
		placeholder = "Type to filter"
	}

	return p.band(bandField, prompt+p.field("")+p.Paint.Do(rowtext.TokenDim, placeholder), width)
}

// summary says what the list is about and how many providers may answer.
func (p *Page) summary(all []routing.Route, width int) string {
	name, text := p.Model, ""
	open := len(routing.Open(all))

	switch {
	case p.Model == "":
		name, text = "All providers", "no model in use"
	case len(all) == 0:
	case open < len(all):
		text = fmt.Sprintf("%d of %d providers may answer", open, len(all))
		if rowtext.Visible(name+text)+gapCells > width {
			text = fmt.Sprintf("%d of %d", open, len(all))
		}
	default:
		text = rowtext.Plural(len(all), "provider")
	}

	name = rowtext.Cut(name, max(width-len(text)-gapCells, 1))

	return p.Paint.Strong(rowtext.TokenText, name) +
		p.Paint.Do(rowtext.TokenMuted, rowtext.Cut("  "+text, max(width-rowtext.Visible(name), 0)))
}

// nothing says why the list is empty. filtered reports that the filter hides providers.
func (p *Page) nothing(filtered bool, width int) []string {
	view := p.View()

	switch {
	case filtered:
		return p.empty("No provider matches", "Press esc to clear the filter.", width)
	case view.Reading:
		return []string{p.Paint.Do(rowtext.TokenMuted, "Reading the providers"+rowtext.GlyphEllipsis)}
	case !p.Settings.Reads():
		return p.empty("Reading is off", readOff, width)
	case errors.Is(view.Err, api.ErrNotFound) && p.Model != "":
		return p.empty("No providers for this model", "OpenRouter does not list "+p.Model+".", width)
	case view.Err != nil:
		return p.empty("The providers could not be read", why(view.Err), width)
	default:
		return p.empty("No providers yet", "Choose an OpenRouter model, or type /openrouter model and its ID.", width)
	}
}

const readOff = "Turn on Read providers and account in the OpenRouter page of /settings."

// why says in plain words why OpenRouter did not answer, and what to do.
func why(err error) string {
	switch {
	case errors.Is(err, api.ErrDenied):
		return "OpenRouter refused the key. Connect again with /login."
	case errors.Is(err, api.ErrStatus):
		return err.Error() + ". Open this again in a minute."
	default:
		return "OpenRouter did not answer. Open this again in a minute."
	}
}

// empty is what a list without rows shows: what is missing, and what to do.
func (p *Page) empty(head, hint string, width int) []string {
	lines := rowtext.Wrap(hint, width)
	for i, line := range lines {
		lines[i] = p.Paint.Do(rowtext.TokenMuted, line)
	}

	return append([]string{p.Paint.Strong(rowtext.TokenText, head)}, lines...)
}

func until(t *time.Time) string {
	if t == nil {
		return ""
	}

	return "in " + rowtext.Until(time.Now(), t.Unix())
}
