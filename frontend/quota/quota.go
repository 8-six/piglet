// Package quota is a provider's quota and the Quota overlay that shows it.
package quota

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/states"
	"github.com/8-six/truffle/frontend/style"
)

// Action is what the frontend does after a key in the Quota overlay.
type Action int

// The actions of View.Key.
const (
	None Action = iota
	Close
	Copy
)

// View is the Quota overlay: a bar per window, then the sections the provider returned (credits and spend, per-model
// limits, history, cache and other figures), and a detail page for a window, a model or a history.
type View struct {
	dialog.Pane // the page scrolls; Scroll, Page, Top and Bottom are its keys

	Data Data
	Now  time.Time
	// Hide names the sections the settings turn off.
	Hide   map[string]bool
	Cursor int // index into the items

	depth dialog.Depth // the detail page is one level down
	focus entry
	text  []string // the last page drawn, without colour, for the clipboard
}

// entry is a line that takes the focus: a section header, or a window, model or history row.
type entry struct {
	section string
	kind    string // "", "window", "model" or "series"; "" is the header
	index   int
}

const (
	kindWindow = "window"
	kindModel  = "model"
	kindSeries = "series"

	gutter       = 1
	labelMax     = 14
	minBar       = 6
	percentWidth = 4 // "100%"
	sparkMax     = 24
)

//nolint:gochecknoglobals // fixed hints
var (
	hintDetails = dialog.Hint{Key: dialog.KeyEnter, Desc: "details"}
	hintCopy    = dialog.Hint{Key: "c", Desc: "copy"}

	listHints   = []dialog.Hint{dialog.HintChoose, hintDetails, hintCopy, dialog.HintClose}
	detailHints = []dialog.Hint{dialog.HintScroll, dialog.HintPages, hintCopy, dialog.HintBack}
)

// Open starts on the list page with the first item focused.
func (v *View) Open() {
	*v = View{Data: v.Data, Now: v.Now, Hide: v.Hide}
	v.Follow()
}

// Detailed reports whether the detail page shows.
func (v *View) Detailed() bool { return v.depth.Deep() }

// Text is the page as plain text, for the clipboard.
func (v *View) Text() string { return strings.Join(v.text, "\n") }

// Render draws the overlay centred in area; hover is the index of the item under the pointer, -1 for none.
func (v *View) Render(palette style.Palette, area dialog.Area, hover int) dialog.Block {
	width, height := dialog.Size(area)
	text := dialog.PaneText(width, gutter)

	var layout pageLayout
	if v.Detailed() {
		layout = pageLayout{lines: v.detailLines(palette, text)}
	} else {
		layout = v.listLines(palette, text, hover)
	}

	v.text = make([]string, len(layout.lines))
	for i, line := range layout.lines {
		v.text[i] = ansi.Strip(line)
	}

	v.Fit(len(layout.lines), height)
	v.Reveal(layout.itemLine, v.Cursor)

	hints := listHints
	if v.Detailed() {
		hints = detailHints
	}

	if !v.Data.Usable() {
		hints = []dialog.Hint{dialog.HintClose}
	}

	lines := dialog.Render(palette, width, dialog.Frame{
		Title: "Quota", Meta: v.titleInfo(palette), Parts: v.Visible(palette, layout.lines, text, gutter),
		Help: dialog.HelpLine(palette, hints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y, List: v.hits(layout)}
}

// SummaryLines renders quota graphs and figures without focus targets for the Context overlay.
func (v *View) SummaryLines(palette style.Palette, width int) []string {
	if !v.Data.Usable() || len(v.sections()) == 0 {
		return nil
	}

	title := "Quota"
	if provider := Title(v.Data.Provider); provider != "" {
		title += " " + style.DetailSeparator + " " + provider
	}

	lines := []string{dialog.SectionHeader(palette, title, width)}
	labelWidth := v.labelWidth()

	for _, section := range v.sections() {
		lines = append(lines, palette.Fg(style.FgSubtle, sectionTitle(section)))

		for _, row := range v.sectionRows(palette, section, width, labelWidth) {
			lines = append(lines, "  "+row.text)
		}
	}

	return lines
}

// Click opens the detail page of the item at index.
func (v *View) Click(index int) {
	items := v.items()
	if v.Detailed() || index < 0 || index >= len(items) {
		return
	}

	v.Cursor = index
	v.activate()
}

// Key handles one key press. taken is false for what must reach PiG: terminal replies and ctrl+c.
func (v *View) Key(input string) (act Action, taken bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return None, false
	}

	if k.Release {
		return None, true
	}

	if k.Plain() {
		return v.plain(k.Text), true
	}

	cmd := dialog.Bind(k)

	if cmd == dialog.CmdClose || (k.Name == keys.Backspace && v.Detailed()) {
		if v.back() {
			return Close, true
		}

		return None, true
	}

	v.command(cmd)

	return None, true
}

const stampLayout = "Mon 02 Jan 15:04"

// titleInfo is the provider and plan right of the title.
func (v *View) titleInfo(palette style.Palette) string {
	name := Title(v.Data.Provider)
	if name == "" { // no data yet: the frame draws its rule to the corner
		return ""
	}

	info := palette.Fg(style.FgMostSubtle, name)
	if v.Data.Plan != "" {
		info += " " + palette.Fg(style.Separator, style.DetailSeparator) + " " + palette.Fg(style.FgBase, v.Data.Plan)
	}

	return info
}

// detailLines is the detail page of the focused window, model or history: every figure the provider gave for it.
func (v *View) detailLines(palette style.Palette, _ int) []string {
	var lines []string

	add := func(key, value string) {
		if value != "" {
			lines = append(lines, kv(palette, key, value, kvWidth))
		}
	}

	switch v.focus.kind {
	case kindWindow:
		v.windowDetail(add, v.Data.Windows, v.focus.index)
	case kindModel:
		if v.focus.index < len(v.Data.Models) {
			m := v.Data.Models[v.focus.index]
			add("Model", m.Model)
			add("Status", m.Status)

			if m.AvailableAt > 0 {
				add("Available", time.Unix(m.AvailableAt, 0).Format(stampLayout))
			}

			for i := range m.Windows {
				lines = append(lines, "")

				v.windowDetail(add, m.Windows, i)
			}
		}
	case kindSeries:
		lines = v.seriesDetail(palette)
	default:
	}

	if len(lines) == 0 {
		lines = []string{palette.Fg(style.FgMostSubtle, "Nothing more to show.")}
	}

	return lines
}

func kv(palette style.Palette, key, value string, keyWidth int) string {
	return dialog.KeyValue(palette, key, value, keyWidth)
}

const kvWidth = 10

// windowDetail adds the figures of one window.
func (v *View) windowDetail(add func(key, value string), windows []Window, index int) {
	if index >= len(windows) {
		return
	}

	w := windows[index]

	add("Window", w.Label)
	add("Used", strconv.Itoa(w.Percent())+"%")

	if w.Seconds > 0 {
		add("Length", Countdown(time.Duration(w.Seconds)*time.Second))
	}

	if left, ok := w.Left(v.Now); ok {
		add("Resets in", Countdown(left))
		add("Resets at", time.Unix(w.ResetsAt, 0).Format(stampLayout))
	}
}

func (v *View) seriesDetail(palette style.Palette) []string {
	if v.focus.index >= len(v.Data.History) {
		return nil
	}

	s := v.Data.History[v.focus.index]
	lines := []string{kv(palette, "History", s.Label, kvWidth)}

	for _, p := range s.Points {
		when := ""
		if p.At > 0 {
			when = time.Unix(p.At, 0).Format(stampLayout)
		}

		lines = append(lines, kv(palette, when, formatValue(p.Value, s.Unit), len(stampLayout)))
	}

	return lines
}

func (v *View) plain(text string) Action {
	switch text {
	case "q":
		if v.back() {
			return Close
		}
	case "c":
		return Copy
	default:
		v.command(dialog.ReadingCommand(text))
	}

	return None
}

func (v *View) command(cmd dialog.Command) {
	if v.Detailed() {
		v.scrollDetail(cmd)

		return
	}

	switch cmd { //nolint:exhaustive // only the moves and select act on the list
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		v.Cursor = max(dialog.Step(len(v.items()), v.Cursor, cmd), 0)
		v.Follow()
	case dialog.CmdSelect:
		v.activate()
	default:
	}
}

func (v *View) scrollDetail(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moves scroll
	case dialog.CmdUp:
		v.Scroll(-1)
	case dialog.CmdDown:
		v.Scroll(1)
	case dialog.CmdPageUp:
		v.Page(-1)
	case dialog.CmdPageDown:
		v.Page(1)
	case dialog.CmdTop:
		v.Top()
	case dialog.CmdBottom:
		v.Bottom()
	default:
	}
}

// sections are the sections drawn: those with data that the settings leave on. Windows always show.
func (v *View) sections() []string {
	all := v.Data.Sections()

	return slices.DeleteFunc(all, func(s string) bool { return s != SectionWindows && v.Hide[s] })
}

// items are the lines that take the focus, in order: every header, and the rows of the sections that are open.
func (v *View) items() []entry {
	var out []entry

	for _, s := range v.sections() {
		switch s {
		case SectionWindows:
			for i := range v.Data.Windows {
				out = append(out, entry{section: s, kind: kindWindow, index: i})
			}
		case SectionModels:
			for i := range v.Data.Models {
				out = append(out, entry{section: s, kind: kindModel, index: i})
			}
		case SectionHistory:
			for i := range v.Data.History {
				out = append(out, entry{section: s, kind: kindSeries, index: i})
			}
		default:
		}
	}

	return out
}

func (v *View) current() (entry, bool) {
	items := v.items()
	if len(items) == 0 {
		return entry{}, false
	}

	return items[min(max(v.Cursor, 0), len(items)-1)], true
}

func (v *View) activate() {
	it, ok := v.current()

	if !ok {
		return
	}

	v.focus = it
	v.Rewind()
	v.depth.Push()
}

// back leaves the detail page, and reports true on the list page, where esc closes the overlay.
func (v *View) back() (closed bool) {
	if v.depth.Back() {
		return true
	}

	v.Restart()

	return false
}

// pageLayout is what the page's lines came to: the rows, and which line holds which item.
type pageLayout struct {
	lines    []string
	itemLine []int    // line of each item
	rowAt    []string // item index of each line, "" for lines with none
}

// pageRow is one line of a section; focusable rows are items.
type pageRow struct {
	text      string
	focusable bool
}

func sectionTitle(section string) string {
	switch section {
	case SectionWindows:
		return "Plan usage"
	case SectionCredits:
		return "Credits and spend"
	case SectionModels:
		return "Models"
	case SectionHistory:
		return "History"
	default:
		return "Analytics"
	}
}

// listLines is the list page: the sections that have data, then when the figures were read.
func (v *View) listLines(palette style.Palette, text, hover int) pageLayout {
	var layout pageLayout

	if !v.Data.Usable() {
		layout.lines = states.Empty(palette, "No quota data yet",
			"Turn on a provider's fetch in the Truffle settings, or install an extension that publishes it.", text)

		return layout
	}

	items := v.items()
	v.Cursor = min(max(v.Cursor, 0), max(len(items)-1, 0))

	put := func(line string, item int) {
		if item >= 0 {
			layout.itemLine = append(layout.itemLine, len(layout.lines))
		}

		layout.lines = append(layout.lines, line)
		layout.rowAt = append(layout.rowAt, dialog.ItemID(item))
	}

	labelWidth := v.labelWidth()
	next := 0

	for i, section := range v.sections() {
		if i > 0 {
			put("", -1)
		}

		put(dialog.SectionHeader(palette, sectionTitle(section), text), -1)

		rows := v.sectionRows(palette, section, text, labelWidth)
		for _, row := range rows {
			if row.focusable {
				put(dialog.HighlightRow(palette, "  "+row.text, text, next == v.Cursor, next == hover), next)
				next++

				continue
			}

			put("  "+row.text, -1)
		}
	}

	if v.Data.UpdatedAt > 0 {
		put("", -1)
		put(palette.Fg(style.FgMostSubtle, "Read "+Elapsed(v.Data.UpdatedAt, v.Now)), -1)
	}

	return layout
}

// labelWidth is the width of the label column shared by the window rows.
func (v *View) labelWidth() int {
	most := 0

	for _, w := range v.Data.Windows {
		most = max(most, ansi.StringWidth(w.Label))
	}

	return min(most, labelMax)
}

func (v *View) sectionRows(palette style.Palette, section string, text, labelWidth int) []pageRow {
	switch section {
	case SectionWindows:
		return v.windowRows(palette, v.Data.Windows, text, labelWidth, 0, true)
	case SectionCredits:
		return v.creditRows(palette, text)
	case SectionModels:
		return v.modelRows(palette, text)
	case SectionHistory:
		return v.historyRows(palette, text)
	default:
		return v.analyticRows(palette, text)
	}
}

// windowRows is one row per window: label, a bar in the limit's colour, the percent and the reset countdown.
func (v *View) windowRows(
	palette style.Palette, windows []Window, text, labelWidth, indent int, focusable bool,
) []pageRow {
	resets := 0

	for _, w := range windows {
		resets = max(resets, ansi.StringWidth(v.resetText(w)))
	}

	resetCells := 0 // the reset column and the two blanks before it, when any window has one
	if resets > 0 {
		resetCells = resets + 2 //nolint:mnd // the gap
	}

	rows := make([]pageRow, 0, len(windows))

	for _, w := range windows {
		label := palette.Fg(style.FgBase, pad(w.Label, labelWidth))
		percent := palette.Bold(style.LimitToken(w.Used), dialog.PadLeft(strconv.Itoa(w.Percent())+"%", percentWidth))
		reset := palette.Fg(style.FgMoreSubtle, v.resetText(w))

		// The bar takes what the label, the percent and the reset column leave, with a blank on each side of it, so the
		// percent ends at the right edge when no window resets.
		room := text - focusMarkWidth - indent - labelWidth - 2 - percentWidth - resetCells

		line := label + " " + percent
		if room >= minBar {
			line = label + " " + style.Bar(palette, w.Used, room, style.LimitToken(w.Used)) + " " + percent
		}

		if resets > 0 && text-ansi.StringWidth(line) >= resets+2 {
			line += "  " + reset
		}

		rows = append(rows, pageRow{text: strings.Repeat(" ", indent) + line, focusable: focusable})
	}

	return rows
}

// resetText is "resets in 4h 17m", or "" when the provider gave no reset time.
func (v *View) resetText(w Window) string {
	left, ok := w.Left(v.Now)
	if !ok {
		return ""
	}

	return "resets in " + Countdown(left)
}

// Data is one provider's quota.
type Data struct {
	Provider string `json:"provider"`
	Plan     string `json:"plan,omitempty"`
	// UpdatedAt is when the figures were read, Unix seconds.
	UpdatedAt int64        `json:"updatedAt"`
	Windows   []Window     `json:"windows"`
	Credits   *Credits     `json:"credits,omitempty"`
	Spend     *Spend       `json:"spend,omitempty"`
	Models    []ModelLimit `json:"models,omitempty"`
	History   []Series     `json:"history,omitempty"`
	Cache     *Cache       `json:"cache,omitempty"`
	Analytics []Metric     `json:"analytics,omitempty"`
}

// Window is one rate limit: the share of it used and when it resets.
type Window struct {
	ID    string `json:"id,omitempty"`
	Label string `json:"label"`
	// Used is the percent used, 0 to 100; values outside are clamped when drawn.
	Used float64 `json:"used"`
	// ResetsAt is Unix seconds, 0 when unknown.
	ResetsAt int64 `json:"resetsAt,omitempty"`
	// Seconds is the length of the window, 0 when unknown.
	Seconds int64 `json:"seconds,omitempty"`
}

// Credits is the provider's prepaid balance. Balance is the provider's own text, with its unit.
type Credits struct {
	Has       bool   `json:"has"`
	Unlimited bool   `json:"unlimited,omitempty"`
	Balance   string `json:"balance,omitempty"`
}

// Spend is what was spent against a spending limit, in Currency; a nil figure is one the provider did not give.
type Spend struct {
	Used     *float64 `json:"used,omitempty"`
	Limit    *float64 `json:"limit,omitempty"`
	Currency string   `json:"currency,omitempty"`
	Period   string   `json:"period,omitempty"`
	Reached  bool     `json:"reached,omitempty"`
}

// ModelLimit is what the provider says about one model: whether it can be used now, when it can again, and limits of
// its own.
type ModelLimit struct {
	Model       string   `json:"model"`
	Status      string   `json:"status,omitempty"`
	AvailableAt int64    `json:"availableAt,omitempty"`
	Windows     []Window `json:"windows,omitempty"`
}

// Series is a history the provider returned, oldest point first.
type Series struct {
	Label  string  `json:"label"`
	Unit   string  `json:"unit,omitempty"`
	Points []Point `json:"points"`
}

// Point is one sample of a Series; At is Unix seconds.
type Point struct {
	At    int64   `json:"at,omitempty"`
	Value float64 `json:"value"`
}

// Cache is prompt-cache figures the provider returned, in tokens.
type Cache struct {
	Read  int `json:"read,omitempty"`
	Write int `json:"write,omitempty"`
	Input int `json:"input,omitempty"`
	// HitRate is the provider's own percentage, nil when it gave none.
	HitRate *float64 `json:"hitRate,omitempty"`
}

// Metric is any other figure the provider returned, as a label and the text to show.
type Metric struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Section names, in the order the overlay draws them.
const (
	SectionWindows   = "windows"
	SectionCredits   = "credits"
	SectionModels    = "models"
	SectionHistory   = "history"
	SectionAnalytics = "analytics"
)

// Usable reports whether d has anything to draw: a provider and at least one window.
func (d *Data) Usable() bool { return d != nil && d.Provider != "" && len(d.Windows) > 0 }

// Sections are the sections of d that have data, in drawing order. Cache figures join the analytics section.
func (d *Data) Sections() []string {
	if !d.Usable() {
		return nil
	}

	out := []string{SectionWindows}

	if d.Credits != nil || d.Spend != nil {
		out = append(out, SectionCredits)
	}

	if len(d.Models) > 0 {
		out = append(out, SectionModels)
	}

	if len(d.History) > 0 {
		out = append(out, SectionHistory)
	}

	if d.Cache != nil || len(d.Analytics) > 0 {
		out = append(out, SectionAnalytics)
	}

	return out
}

//nolint:gochecknoglobals // fixed display names
var providerNames = map[string]string{
	"openai-codex": "OpenAI Codex", "openai": "OpenAI", "anthropic": "Anthropic", "openrouter": "OpenRouter",
	"kimi-coding": "Kimi Code", "zai": "Z.ai", "xai": "xAI", "ollama-cloud": "Ollama Cloud",
	"opencode-go": "OpenCode Go", "synthetic": "Synthetic", "commandcode": "CommandCode", "claude": "Claude",
}

// Title is a provider id as a display name: "openai-codex" reads "OpenAI Codex", and an unknown id is title-cased.
func Title(id string) string {
	if name, ok := providerNames[id]; ok {
		return name
	}

	words := strings.FieldsFunc(id, func(r rune) bool { return r == '-' || r == '_' })
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}

	return strings.Join(words, " ")
}

// creditRows are the balance and the spend the provider reported.
func (v *View) creditRows(palette style.Palette, _ int) []pageRow {
	rows := make([]pageRow, 0, 3) //nolint:mnd // credits, spend and the limit note

	if c := v.Data.Credits; c != nil {
		rows = append(rows, pageRow{text: kv(palette, "Credits", creditText(c), kvWidth)})
	}

	if s := v.Data.Spend; s != nil {
		rows = append(rows, pageRow{text: kv(palette, "Spend", spendText(s), kvWidth)})

		if s.Reached {
			rows = append(rows, pageRow{text: palette.Fg(style.Warning, style.WarningIcon+" spending limit reached")})
		}
	}

	return rows
}

// modelRows are one focusable row per model, with the model's own windows under it.
func (v *View) modelRows(palette style.Palette, text int) []pageRow {
	rows := make([]pageRow, 0, len(v.Data.Models))

	nameWidth := 0

	for _, m := range v.Data.Models {
		nameWidth = max(nameWidth, len([]rune(m.Model)))
	}

	nameWidth = min(nameWidth, text/2) //nolint:mnd // half the row for names

	for _, m := range v.Data.Models {
		token := style.Success
		if m.Status != "" && m.Status != statusAvailable {
			token = style.Warning
		}

		line := palette.Fg(token, style.StatusDot) + " " + palette.Fg(style.FgBase, pad(m.Model, nameWidth))
		if m.Status != "" {
			line += " " + palette.Fg(style.FgMoreSubtle, m.Status)
		}

		if m.AvailableAt > 0 {
			line += " " + palette.Fg(style.FgMostSubtle, "until "+time.Unix(m.AvailableAt, 0).Format("Mon 15:04"))
		}

		rows = append(rows, pageRow{text: line, focusable: true})

		rows = append(rows, v.windowRows(palette, m.Windows, text, windowLabelWidth(m.Windows), focusMarkWidth, false)...)
	}

	return rows
}

const statusAvailable = "available"

func windowLabelWidth(windows []Window) int {
	most := 0

	for _, w := range windows {
		most = max(most, len([]rune(w.Label)))
	}

	return min(most, labelMax)
}

// historyRows are one focusable row per series: its label, a sparkline of its points and the latest value.
func (v *View) historyRows(palette style.Palette, text int) []pageRow {
	rows := make([]pageRow, 0, len(v.Data.History))

	for _, s := range v.Data.History {
		values := make([]float64, len(s.Points))
		for i, p := range s.Points {
			values[i] = p.Value
		}

		last := ""
		if n := len(values); n > 0 {
			last = formatValue(values[n-1], s.Unit)
		}

		width := min(sparkMax, max(1, text-focusMarkWidth-kvWidth-len(last)-2)) //nolint:mnd // the gaps
		line := palette.Fg(style.TextMuted, pad(s.Label, kvWidth)) + " " + style.Sparkline(palette, values, width) +
			" " + palette.Fg(style.FgBase, last)

		rows = append(rows, pageRow{text: line, focusable: true})
	}

	return rows
}

// analyticRows are the cache figures, then every other figure the provider returned.
func (v *View) analyticRows(palette style.Palette, _ int) []pageRow {
	var rows []pageRow

	keyWidth := kvWidth

	for _, m := range v.Data.Analytics {
		keyWidth = min(max(keyWidth, len([]rune(m.Label))), labelMax+kvWidth)
	}

	if c := v.Data.Cache; c != nil {
		var parts []string

		for _, f := range []struct {
			label string
			n     int
		}{{"read", c.Read}, {"write", c.Write}, {"input", c.Input}} {
			if f.n > 0 {
				parts = append(parts, f.label+" "+style.Compact(f.n))
			}
		}

		if c.HitRate != nil {
			parts = append(parts, fmt.Sprintf("hit %.1f%%", *c.HitRate))
		}

		value := strings.Join(parts, " "+style.DetailSeparator+" ")
		rows = append(rows, pageRow{text: kv(palette, "Cache", value, keyWidth)})
	}

	for _, m := range v.Data.Analytics {
		rows = append(rows, pageRow{text: kv(palette, m.Label, m.Value, keyWidth)})
	}

	return rows
}

// hits names the item rows in view; the detail page has none.
func (v *View) hits(l pageLayout) *dialog.ListHit {
	if v.Detailed() {
		return nil
	}

	return v.Hits(l.rowAt)
}

func creditText(c *Credits) string {
	switch {
	case c.Unlimited:
		return "unlimited"
	case c.Balance != "" && c.Has:
		return c.Balance
	case c.Balance != "":
		return c.Balance + " (none left)"
	case c.Has:
		return "available"
	default:
		return "none"
	}
}

func spendText(s *Spend) string {
	money := func(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) + " " + s.Currency }

	var text string

	switch {
	case s.Used != nil && s.Limit != nil:
		text = money(*s.Used) + " of " + money(*s.Limit)
	case s.Used != nil:
		text = money(*s.Used)
	case s.Limit != nil:
		text = "limit " + money(*s.Limit)
	default:
		text = "no limit set"
	}

	if s.Period != "" {
		text += " per " + s.Period
	}

	return strings.TrimSpace(text)
}

func formatValue(v float64, unit string) string {
	text := strconv.FormatFloat(v, 'f', -1, 64)
	if v >= 1000 { //nolint:mnd // the compact form starts at a thousand
		text = style.Compact(int(v))
	}

	return strings.TrimSpace(text + " " + unit)
}

// pad cuts s to width cells or pads it with spaces.
func pad(s string, width int) string {
	s = ansi.Truncate(s, width, style.Ellipsis)

	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}

const focusMarkWidth = 2 // the focus glyph and a space, or two spaces

// Percent is the window's used percent rounded and held to 0..100.
func (w Window) Percent() int { return int(math.Round(min(max(w.Used, 0), percentOf))) }

const percentOf = 100

// Left is the time until the window resets, never negative; ok is false when the reset time is unknown.
func (w Window) Left(now time.Time) (left time.Duration, ok bool) {
	if w.ResetsAt <= 0 {
		return 0, false
	}

	return max(0, time.Unix(w.ResetsAt, 0).Sub(now)), true
}

const day = 24 * time.Hour

// Short abbreviates a duration to its largest unit: 4d, 3h, 12m; "" under a minute.
func Short(d time.Duration) string {
	switch {
	case d >= 2*day:
		return fmt.Sprintf("%dd", int(d/day))
	case d >= time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d >= time.Minute:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return ""
	}
}

// Countdown is a duration to its two largest units for the overlay: 2d 4h, 4h 17m, 12m, "now" under a minute.
func Countdown(d time.Duration) string {
	switch {
	case d >= day:
		return fmt.Sprintf("%dd %dh", int(d/day), int((d % day).Hours()))
	case d >= time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int((d % time.Hour).Minutes()))
	case d >= time.Minute:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return "now"
	}
}

// Elapsed is how long ago at was, to the largest unit: "5m ago", "2h ago"; "just now" under a minute.
func Elapsed(at int64, now time.Time) string {
	if at <= 0 {
		return ""
	}

	short := Short(max(0, now.Sub(time.Unix(at, 0))))
	if short == "" {
		return "just now"
	}

	return short + " ago"
}
