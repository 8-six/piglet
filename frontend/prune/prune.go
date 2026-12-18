// Package prune is the pig-prune report as truffle-core writes it in the live file's "prune"
// object (see docs/ref/prune.md), and what the Context overlay and the sidebar draw from it: tokens saved by kind, the
// cache's age and what is left of its lifetime, the gate's verdict, the sidebar's one line and the Pruning section of
// the Context overlay.
package prune

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/states"
	"github.com/8-six/truffle/frontend/style"
)

// Data is the report. Tokens are PiG's estimate, characters over four. The zero value is no report.
type Data struct {
	Enabled  bool `json:"enabled"`
	Paused   bool `json:"paused"`
	Requests int  `json:"requests"`

	Profile  Profile        `json:"profile"`
	Cache    Cache          `json:"cache"`
	Applied  Applied        `json:"applied"`
	Pending  Pending        `json:"pending"`
	Decision Decision       `json:"decision"`
	Cap      Cap            `json:"cap"`
	Compress Compress       `json:"compress"`
	Nudge    Nudge          `json:"nudge"`
	Settings SettingsStatus `json:"settings"`
	Pruned   []Call         `json:"pruned,omitempty"` // oldest first
}

// Call is a tool call whose result the last request carried as a placeholder.
type Call struct {
	ID     string `json:"id"`
	Tool   string `json:"tool"`
	Target string `json:"target,omitempty"`
	Kind   string `json:"kind"`
	Turn   int    `json:"turn"`
	Tokens int    `json:"tokens"`
}

// Profile is how the active model's cache is priced. TTLSeconds is the cache's lifetime, 0 when unknown.
type Profile struct {
	Name        string  `json:"name"`
	Read        float64 `json:"read"`
	Write       float64 `json:"write"`
	TTLSeconds  int     `json:"ttlSeconds"`
	TTLObserved bool    `json:"ttlObserved"`
	Known       bool    `json:"known"`
}

// Cache is the state when the report was made: warm, cold, invalidated or unknown. LastResponseAt is Unix milliseconds.
type Cache struct {
	State          string `json:"state"`
	LastResponseAt int64  `json:"lastResponseAt,omitempty"`
}

// Applied is what pruning removed. ByKind and Tokens are PiG's token estimates; RebuildCost and NetSavings come from
// real session usage entries (cache-miss tokens and saved token-requests minus rebuild cost).
type Applied struct {
	Results     map[string]int `json:"results"`
	LastRequest int            `json:"lastRequest"`
	Tokens      int            `json:"tokens"`
	ByKind      map[string]int `json:"byKind"`
	RebuildCost int            `json:"rebuildCost"`
	NetSavings  int            `json:"netSavings"`
}

// Pending is what waits for the gate.
type Pending struct {
	Results int `json:"results"`
	Tokens  int `json:"tokens"`
}

// Decision is the gate's last verdict, with its reason in words.
type Decision struct {
	Apply       bool    `json:"apply"`
	Warm        bool    `json:"warm"`
	Reason      string  `json:"reason,omitempty"`
	Horizon     int     `json:"horizon"`
	Removed     int     `json:"removed"`
	Tail        int     `json:"tail"`
	Margin      float64 `json:"margin"`
	Saving      float64 `json:"saving"`
	Rebuild     float64 `json:"rebuild"`
	RebuildCost int     `json:"rebuildCost"`
}

// Cap is the context cap; Percent is used over MaxTokens and may pass 100 until the next compaction.
type Cap struct {
	Enabled     bool    `json:"enabled"`
	Active      bool    `json:"active"`
	MaxTokens   int     `json:"maxTokens"`
	Used        int     `json:"used,omitempty"`
	Percent     float64 `json:"percent,omitempty"`
	Compacting  bool    `json:"compacting"`
	Compactions int     `json:"compactions"`
	PreExpiries int     `json:"preExpiries,omitempty"`
}

// Compress is the optional compress tool; Results counts the outputs it replaced.
type Compress struct {
	Enabled      bool `json:"enabled"`
	Results      int  `json:"results"`
	Queued       int  `json:"queued"`
	QueuedTokens int  `json:"queuedTokens"`
}

// Nudge is the compression nudge state.
type Nudge struct {
	Count      int   `json:"count"`
	LastTokens int   `json:"lastTokens,omitempty"`
	LastAt     int64 `json:"lastAt,omitempty"`
}

// SettingsStatus lists pruning settings validation errors and unknown keys.
type SettingsStatus struct {
	Errors      []string `json:"errors,omitempty"`
	UnknownKeys []string `json:"unknownKeys,omitempty"`
}

// Kinds are the kinds of prune in the order they are listed, with the words the overlay uses.
var Kinds = []Kind{ //nolint:gochecknoglobals // fixed labels
	{"duplicate", "Repeated calls"},
	{"superseded", "Superseded reads"},
	{"failed", "Failed calls"},
	{"compress", "Compressed"},
	{"hand", "Pruned by hand"},
}

// Kind is one kind of prune and its label.
type Kind struct{ ID, Label string }

// Shown reports whether there is anything to draw: the extension reported, so the section means something.
func (d Data) Shown() bool {
	return d.Enabled || d.Requests > 0 || d.Applied.Tokens > 0 || d.Compress.Enabled
}

// Saved is the tokens a kind saved, summed over requests.
func (d Data) Saved(kind string) int { return d.Applied.ByKind[kind] }

// Brief is the sidebar's one line: "pruning off", "pruning paused", or the saved tokens and the pending ones.
func (d Data) Brief() string {
	switch {
	case d.Paused:
		return "Prune paused"
	case !d.Enabled:
		return "Prune off"
	}

	line := "Prune saved " + format.Tokens(d.Applied.LastRequest)
	if d.Pending.Tokens > 0 {
		line += " " + style.DetailSeparator + " " + format.Tokens(d.Pending.Tokens) + " pending"
	}

	return line
}

// Age is the time since the last response, false when none is known.
func (d Data) Age(now time.Time) (time.Duration, bool) {
	if d.Cache.LastResponseAt <= 0 {
		return 0, false
	}

	return max(now.Sub(time.UnixMilli(d.Cache.LastResponseAt)), 0), true
}

// CacheLine is the cache state with its age and what is left of its lifetime: "warm · 2m 10s old · 2m 50s left".
func (d Data) CacheLine(now time.Time) string {
	state := d.Cache.State
	if state == "" {
		state = "unknown"
	}

	age, ok := d.Age(now)
	if !ok {
		return state
	}

	ttl := time.Duration(d.Profile.TTLSeconds) * time.Second
	if ttl <= 0 {
		return state + " " + style.DetailSeparator + " " + format.Duration(age) + " old"
	}

	left := ttl - age
	if left > 0 {
		return state + " " + style.DetailSeparator + " " + format.Duration(age) + " old " +
			style.DetailSeparator + " " + format.Duration(left) + " left"
	}

	if state == "warm" {
		state = "cold"
	}

	return state + " " + style.DetailSeparator + " " + format.Duration(age) + " old"
}

// Restore is the Pruned overlay: the tool calls whose results pruning replaced, newest first. Enter or a click on one
// asks pig-prune to bring its full result back from the next request on.
type Restore struct {
	Calls  []Call // as the report lists them, oldest first
	Cursor int    // index into the rows, newest first

	scroll dialog.Scroll
	view   int
}

// Open starts with the newest call focused.
func (r *Restore) Open() { *r = Restore{Calls: r.Calls} }

// Target is the ID of the focused call, "" when nothing is pruned.
func (r *Restore) Target() string {
	rows := r.rows()
	if len(rows) == 0 {
		return ""
	}

	return rows[min(max(r.Cursor, 0), len(rows)-1)].ID
}

// Render draws the overlay centred in area; hover is the index of the row under the pointer, -1 for none.
func (r *Restore) Render(palette style.Palette, area dialog.Area, hover int) dialog.Block {
	width, height := dialog.Size(area)
	inner := width - dialog.BorderCells - 2 //nolint:mnd // one cell of padding on each side

	calls := r.rows()
	r.Cursor = min(max(r.Cursor, 0), max(len(calls)-1, 0))

	var parts []string

	var hit *dialog.ListHit

	if len(calls) == 0 {
		r.view = 1

		for _, line := range states.Empty(palette, "Nothing is pruned", "", inner) {
			parts = append(parts, " "+line)
		}
	} else {
		list := make([]dialog.Row, len(calls))
		for i, c := range calls {
			list[i] = dialog.Row{Title: callTitle(c), Note: c.Kind, Info: style.Compact(c.Tokens), Hover: i == hover}
		}

		r.view = dialog.FitView(len(list), height)
		offset := r.scroll.Follow(len(list), r.Cursor, r.view)

		for _, line := range dialog.List(palette, list, r.Cursor, offset, r.view, inner) {
			parts = append(parts, " "+line)
		}

		hit = &dialog.ListHit{Top: dialog.FrameTop, Rows: rowIDs(offset, min(len(list), offset+r.view)), Selected: -1}
	}

	lines := dialog.Render(palette, width, dialog.Frame{
		Title: "Pruned Results", Parts: parts, Help: dialog.HelpLine(palette, restoreHints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y, List: hit}
}

// rows are the calls newest first.
func (r *Restore) rows() []Call {
	calls := slices.Clone(r.Calls)
	slices.Reverse(calls)

	return calls
}

// callTitle is "turn 3 read src/main.go": the turn, the tool and the file it touched.
func callTitle(c Call) string {
	title := "turn " + strconv.Itoa(c.Turn) + " " + c.Tool
	if c.Target != "" {
		title += " " + c.Target
	}

	return title
}

// rowIDs are the mouse targets of the drawn rows: their indexes.
func rowIDs(from, to int) []string {
	ids := make([]string, 0, to-from)
	for i := from; i < to; i++ {
		ids = append(ids, strconv.Itoa(i))
	}

	return ids
}

// Action is what a key asks of the frontend.
type Action int

// The actions of [Restore.Key].
const (
	None Action = iota
	Close
	Bring
)

//nolint:gochecknoglobals // fixed hints
var restoreHints = []dialog.Hint{dialog.HintChoose, {Key: "enter", Desc: "restore"}, dialog.HintClose}

// Key handles one key press. taken is false for what must reach PiG: terminal replies and ctrl+c.
func (r *Restore) Key(input string) (act Action, taken bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return None, false
	}

	if k.Release {
		return None, true
	}

	if k.Plain() {
		if k.Text == "q" {
			return Close, true
		}

		r.move(dialog.ReadingCommand(k.Text))

		return None, true
	}

	switch cmd := dialog.Bind(k); cmd { //nolint:exhaustive // the moves, select and close act
	case dialog.CmdClose:
		return Close, true
	case dialog.CmdSelect:
		if r.Target() == "" {
			return None, true
		}

		return Bring, true
	default:
		r.move(cmd)
	}

	return None, true
}

// Click focuses the row at index and reports whether one is there, to restore.
func (r *Restore) Click(index int) bool {
	if index < 0 || index >= len(r.Calls) {
		return false
	}

	r.Cursor = index

	return true
}

// Scroll moves the focus by delta rows, for the mouse wheel.
func (r *Restore) Scroll(delta int) { r.Cursor = min(max(r.Cursor+delta, 0), max(len(r.Calls)-1, 0)) }

// Page moves the focus by whole views.
func (r *Restore) Page(pages int) { r.Scroll(pages * max(r.view, 1)) }

// Top focuses the newest call.
func (r *Restore) Top() { r.Cursor = 0 }

// Bottom focuses the oldest call.
func (r *Restore) Bottom() { r.Cursor = max(len(r.Calls)-1, 0) }

func (r *Restore) move(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moves act
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		r.Cursor = max(dialog.Step(len(r.Calls), r.Cursor, cmd), 0)
	default:
	}
}

// The widths of the label columns of the Pruning section, and the narrowest cap bar worth drawing.
const (
	labelWidth = 10
	indent     = 2
	minCapBar  = 8
	barGaps    = 2 // the blanks before and after the cap bar
)

// Lines is the Pruning section of the Context overlay, width cells wide: what pruning saved by kind, what waits, the
// cache with a live age, the gate's reason and the context cap. It is empty when the extension reported nothing.
//
//nolint:cyclop,gocognit,funlen // one report pane assembling its rows
func Lines(palette style.Palette, d Data, now time.Time, width int) []string {
	if !d.Shown() {
		return nil
	}

	lines := []string{dialog.SectionHeader(palette, "Pruning", width)}
	row := func(label, value string) {
		lines = append(lines, dialog.Fields(palette, label, value, labelWidth, width, style.FgBase)...)
	}

	row("Status", d.Status())
	row("Saved", fmt.Sprintf("%s tokens over %d requests", style.Short(d.Applied.Tokens), d.Requests))

	for _, kind := range Kinds {
		if tokens := d.Saved(kind.ID); tokens > 0 {
			value := style.Short(tokens) + " tokens"

			for _, line := range dialog.Fields(palette, kind.Label, value, labelWidth-indent, width-indent, style.FgSubtle) {
				lines = append(lines, strings.Repeat(" ", indent)+line)
			}
		}
	}

	if d.Applied.RebuildCost > 0 || d.Applied.NetSavings != 0 {
		row("Rebuild", style.Short(d.Applied.RebuildCost)+" tokens paid")
		row("Net", style.Short(d.Applied.NetSavings)+" tokens")
	}

	row("Last", style.Short(d.Applied.LastRequest)+" tokens left out of the last request")
	row("Pending", fmt.Sprintf("%d results, %s tokens", d.Pending.Results, style.Short(d.Pending.Tokens)))

	if d.Compress.Queued > 0 {
		row("Queued", fmt.Sprintf("%d compress results, %s tokens", d.Compress.Queued, style.Short(d.Compress.QueuedTokens)))
	}

	row("Cache", d.CacheLine(now))

	if d.Profile.Name != "" {
		row("Price", profileLine(d.Profile))
	}

	if d.Decision.Reason != "" {
		row("Gate", d.Decision.Reason)
	}

	if d.decisionNumbers() != "" {
		row("Gate cost", d.decisionNumbers())
	}

	if d.Nudge.Count > 0 {
		row("Nudge", fmt.Sprintf("%d so far, last at %s tokens", d.Nudge.Count, style.Short(d.Nudge.LastTokens)))
	}

	if d.settingsErrors() != "" {
		lines = append(lines, states.Error(palette, "Settings", d.settingsErrors(), width)...)
	}

	if d.Cap.Enabled {
		lines = append(lines, capLines(palette, d, width)...)
	}

	return lines
}

// profileLine is the price source, read/write multiples and TTL with whether it was observed.
func profileLine(p Profile) string {
	ttl := time.Duration(p.TTLSeconds) * time.Second

	observed := "default"
	if p.TTLObserved {
		observed = "observed"
	}

	line := p.Name
	if p.Read != 0 || p.Write != 0 {
		line += fmt.Sprintf(" · read %.3g · write %.3g", p.Read, p.Write)
	}

	if ttl > 0 {
		line += " · TTL " + format.Duration(ttl) + " (" + observed + ")"
	}

	return line
}

func (d Data) decisionNumbers() string {
	dec := d.Decision
	if dec.Horizon == 0 && dec.Removed == 0 && dec.Tail == 0 && dec.Saving == 0 && dec.Rebuild == 0 {
		return ""
	}

	line := fmt.Sprintf("horizon %d · removed %s · tail %s · margin %.2g · saving %.0f · rebuild %.0f",
		dec.Horizon, style.Short(dec.Removed), style.Short(dec.Tail), dec.Margin, dec.Saving, dec.Rebuild)
	if dec.RebuildCost > 0 {
		line += fmt.Sprintf(" · paid %d", dec.RebuildCost)
	}

	return line
}

func (d Data) settingsErrors() string {
	if len(d.Settings.Errors) > 0 {
		return strings.Join(d.Settings.Errors, "; ")
	}

	return strings.Join(d.Settings.UnknownKeys, "; ")
}

// Status is whether pruning acts now, in words.
func (d Data) Status() string {
	switch {
	case d.Paused:
		return "paused (/prune on to resume)"
	case !d.Enabled:
		return "off"
	default:
		return "on"
	}
}

// capLines are the cap's figures and its bar, filled to the share of the cap in use and coloured like any limit.
func capLines(palette style.Palette, d Data, width int) []string {
	c := d.Cap
	figures := style.Short(c.Used) + "/" + style.Short(c.MaxTokens)

	switch {
	case c.Compacting:
		figures += ", compacting"
	case !c.Active:
		figures += ", the window is smaller"
	default:
	}

	room := max(width-labelWidth-ansi.StringWidth(style.Percent(c.Percent))-barGaps, 0)
	lines := dialog.Fields(palette, "Cap", figures, labelWidth, width, style.FgBase)

	if room < minCapBar {
		return lines
	}

	bar := style.Bar(palette, c.Percent, room, style.LimitToken(c.Percent))

	return append(lines, strings.Repeat(" ", labelWidth+1)+bar+
		" "+palette.Bold(style.FgBase, style.Percent(c.Percent)))
}
