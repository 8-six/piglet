// Package agents is the Agents overlay and the pig-agents report behind it.
package agents

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/modelpicker"
	"github.com/8-six/truffle/frontend/style"
)

// View is the Agents overlay. The zero value is ready; Open resets it.
type View struct {
	dialog.Pane // the page scrolls; Scroll, Page, Top and Bottom are its keys

	Data Data
	Now  time.Time
	// Cursor is the index into the items: the runs, then the modes.
	Cursor int

	depth dialog.Depth // the page of one item is one level down
	focus string       // key of the item whose page shows
}

// item is a row that takes the focus: a run or a mode.
type item struct {
	run   Run
	mode  Mode
	isRun bool
}

// key identifies the item across reports: "run:<id>" or "mode:<name>".
func (it item) key() string {
	if it.isRun {
		return "run:" + it.run.ID
	}

	return "mode:" + it.mode.Name
}

const (
	pad      = 1
	barCells = 1 // the scrollbar column
)

// Open starts on the list page with the first item focused.
func (v *View) Open() {
	*v = View{Data: v.Data, Now: v.Now}
	v.Follow()
}

// Detailed reports whether the page of one item shows.
func (v *View) Detailed() bool { return v.depth.Deep() }

// Target is what an action acts on: the ID of the run to stop, or the name of the mode to switch to.
func (v *View) Target() string {
	it, ok := v.current()
	if !ok {
		return ""
	}

	if it.isRun {
		return it.run.ID
	}

	return it.mode.Name
}

// Render draws the overlay centred in area; hover is the index of the row under the pointer, -1 for none.
func (v *View) Render(palette style.Palette, area dialog.Area, hover int) dialog.Block {
	width, height := dialog.Size(area)
	text := max(1, width-dialog.BorderCells-pad*2-barCells)

	var page layout
	if v.Detailed() {
		page = v.detailLines(palette, text)
	} else {
		page = v.listLines(palette, text, hover)
	}

	v.Fit(len(page.lines), height)
	v.Reveal(page.itemLine, v.Cursor)

	lines := dialog.Render(palette, width, dialog.Frame{
		Title: "Agents", Meta: v.titleInfo(palette), Parts: v.Visible(palette, page.lines, text, pad),
		Help: dialog.HelpLine(palette, v.hints(), width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y, List: v.hits(page)}
}

// items are the rows that take the focus: the runs newest first, then the modes.
func (v *View) items() []item {
	out := make([]item, 0, len(v.Data.Runs)+len(v.Data.Modes))

	for _, r := range v.Data.Runs {
		out = append(out, item{run: r, isRun: true})
	}

	for _, m := range v.Data.Modes {
		out = append(out, item{mode: m})
	}

	return out
}

func (v *View) current() (item, bool) {
	items := v.items()
	if len(items) == 0 {
		return item{}, false
	}

	if v.Detailed() {
		for _, it := range items {
			if it.key() == v.focus {
				return it, true
			}
		}
	}

	return items[min(max(v.Cursor, 0), len(items)-1)], true
}

func (v *View) activate() {
	it, ok := v.current()
	if !ok {
		return
	}

	v.focus = it.key()
	v.Rewind()
	v.depth.Push()
}

// back leaves the page of an item, and reports true on the list page, where esc closes the overlay.
func (v *View) back() (closed bool) {
	if v.depth.Back() {
		return true
	}

	v.Restart()

	return false
}

// titleInfo is the mode and the run count right of the title.
func (v *View) titleInfo(palette style.Palette) string {
	if v.Data.Mode == "" {
		return ""
	}

	return " " + palette.Fg(style.FgMostSubtle, v.Data.Summary())
}

// layout is what the page's lines came to: the rows, and which line holds which item.
type layout struct {
	lines    []string
	itemLine []int    // line of each item
	rowAt    []string // item index of each line, "" for lines with none
}

const keyWidth = 9

const (
	runPageRows  = 24 // the detail lines before the task and the report
	modePageRows = 16
)

// detailLines is the page of the focused item.
func (v *View) detailLines(palette style.Palette, text int) layout {
	it, ok := v.current()
	if !ok {
		return layout{}
	}

	if it.isRun {
		return layout{lines: v.runPage(palette, it.run, text)}
	}

	return layout{lines: modePage(palette, it.mode, text)}
}

func (v *View) runPage(palette style.Palette, r Run, text int) []string {
	kv := func(key, value string) string {
		return dialog.KeyValue(palette, key, dialog.Cut(value, text-keyWidth-1), keyWidth)
	}

	lines := make([]string, 0, runPageRows)
	lines = append(lines,
		kv("Run", r.ID+" ("+r.Mode+")"),
		kv("Status", r.Status+" "+style.DetailSeparator+" "+Plural(r.Turns, "turn")+limit(r.MaxTurns)),
		kv("Time", elapsedText(v, r)),
		kv("Model", ModelName(r.Model, r.Thinking)),
		kv("Tokens", tokensText(r)),
	)

	if r.Tool != "" {
		lines = append(lines, kv("Tool", r.Tool))
	}

	if r.Branch != "" {
		lines = append(lines, kv("Branch", r.Branch))
	}

	if r.Error != "" {
		lines = append(lines, kv("Error", r.Error))
	}

	lines = append(lines, "", dialog.SectionHeader(palette, "Task", text))
	lines = append(lines, wrapped(palette, style.FgBase, firstText(r.Prompt, r.Description), text)...)
	lines = append(lines, "", dialog.SectionHeader(palette, "Report", text))

	if r.Report == "" {
		return append(lines, palette.Fg(emptyDim, "No report yet."))
	}

	return append(lines, wrapped(palette, style.FgBase, r.Report, text)...)
}

func modePage(palette style.Palette, m Mode, text int) []string {
	kv := func(key, value string) string {
		return dialog.KeyValue(palette, key, dialog.Cut(value, text-keyWidth-1), keyWidth)
	}

	role := m.Role
	if m.Active {
		role += " " + style.DetailSeparator + " active"
	}

	lines := make([]string, 0, modePageRows)
	lines = append(lines,
		kv("Name", m.Name), kv("Role", role), kv("Model", ModelName(m.Model, m.Thinking)),
		kv("Tools", listText(m.Tools, "all")), kv("Denied", listText(m.Denied, "none")),
		kv("Turns", turnsText(m.MaxTurns)), kv("Source", m.Source),
		"", dialog.SectionHeader(palette, "About", text),
	)

	return append(lines, wrapped(palette, style.FgBase, firstText(m.Description, "No description."), text)...)
}

// wrapped is s wrapped to width cells at word ends, one row per line, in the colour of token.
func wrapped(palette style.Palette, token style.Token, s string, width int) []string {
	return dialog.Wrap(palette, token, s, width)
}

func firstText(values ...string) string {
	for _, s := range values {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}

	return ""
}

func listText(items []string, none string) string {
	if len(items) == 0 {
		return none
	}

	return strings.Join(items, ", ")
}

func turnsText(n int) string {
	if n <= 0 {
		return "from settings"
	}

	return Plural(n, "turn")
}

func limit(n int) string {
	if n <= 0 {
		return ""
	}

	return " of " + strconv.Itoa(n)
}

func tokensText(r Run) string {
	if r.Tokens <= 0 {
		return "none yet"
	}

	text := Tokens(r.Tokens) + " context"
	if r.Output > 0 {
		text += " " + style.DetailSeparator + " " + Tokens(r.Output) + " written"
	}

	return text
}

// Action is what the frontend does after a key in the overlay.
type Action int

// The actions of [View.Key].
const (
	None Action = iota
	Close
	SwitchMode
	StopRun
)

//nolint:gochecknoglobals // fixed hints
var (
	hintOpen   = dialog.Hint{Key: dialog.KeyEnter, Desc: "open"}
	hintMode   = dialog.Hint{Key: "m", Desc: "switch mode"}
	hintStop   = dialog.Hint{Key: "x", Desc: "stop"}
	listHint   = []dialog.Hint{dialog.HintChoose, hintOpen, dialog.HintClose}
	scrollHint = []dialog.Hint{dialog.HintScroll, dialog.HintPages, dialog.HintBack}
)

// Click focuses the row at index and opens its page.
func (v *View) Click(index int) {
	if v.Detailed() || index < 0 || index >= len(v.items()) {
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

// plain handles a printable key: the actions, q to leave and the reading keys.
func (v *View) plain(text string) Action {
	switch text {
	case "q":
		if v.back() {
			return Close
		}
	case "m":
		if it, ok := v.current(); ok && !it.isRun && it.mode.Primary() {
			return SwitchMode
		}
	case "x":
		if it, ok := v.current(); ok && it.isRun && it.run.Live() {
			return StopRun
		}
	default:
		v.command(dialog.ReadingCommand(text))
	}

	return None
}

func (v *View) command(cmd dialog.Command) {
	if v.Detailed() {
		v.scrollPage(cmd)

		return
	}

	switch cmd { //nolint:exhaustive // only the moves and select act on the list
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		v.Cursor = max(dialog.Step(len(v.items()), v.Cursor, cmd), 0)
		v.Follow()
	case dialog.CmdSelect, dialog.CmdRight:
		v.activate()
	default:
	}
}

func (v *View) scrollPage(cmd dialog.Command) {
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
	case dialog.CmdLeft:
		v.back()
	default:
	}
}

// hints are the footer keys of the page; the actions show only where they can act.
func (v *View) hints() []dialog.Hint {
	base := listHint
	if v.Detailed() {
		base = scrollHint
	}

	it, ok := v.current()
	if !ok {
		return base
	}

	out := slices.Clone(base[:len(base)-1])

	switch {
	case it.isRun && it.run.Live():
		out = append(out, hintStop)
	case !it.isRun && it.mode.Primary():
		out = append(out, hintMode)
	default:
	}

	return append(out, base[len(base)-1])
}

// Data is the report. Times are Unix milliseconds. The zero value is no report.
type Data struct {
	// Mode is the active primary mode, [DefaultMode] without one.
	Mode          string `json:"mode"`
	CycleKey      string `json:"cycleKey"`
	MaxConcurrent int    `json:"maxConcurrent"`
	Modes         []Mode `json:"modes"`
	// Runs are the subagent runs, newest first.
	Runs []Run `json:"runs"`
}

// Mode is one agent definition; Role is primary, subagent or all.
type Mode struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Role        string   `json:"role"`
	Model       string   `json:"model"`
	Thinking    string   `json:"thinking"`
	Tools       []string `json:"tools"`
	Denied      []string `json:"denied"`
	MaxTurns    int      `json:"maxTurns"`
	Source      string   `json:"source"`
	Active      bool     `json:"active"`
}

// Run is one subagent run; Status is queued, running, done, failed or stopped.
type Run struct {
	ID          string `json:"id"`
	Mode        string `json:"mode"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Model       string `json:"model"`
	Thinking    string `json:"thinking"`
	Started     int64  `json:"started"`
	Ended       int64  `json:"ended"`
	Tool        string `json:"tool"`
	Turns       int    `json:"turns"`
	MaxTurns    int    `json:"maxTurns"`
	Tokens      int    `json:"tokens"`
	Output      int    `json:"output"`
	Background  bool   `json:"background"`
	Branch      string `json:"branch"`
	Worktree    string `json:"worktree"`
	Prompt      string `json:"prompt"`
	Error       string `json:"error"`
	Report      string `json:"report"`
}

// The statuses of a run.
const (
	Queued  = "queued"
	Running = "running"
	Done    = "done"
	Failed  = "failed"
)

// Shown reports whether the sidebar has a section: any reported mode, default included, or a run to list.
func (d *Data) Shown() bool {
	return d != nil && (d.Mode != "" || len(d.Runs) > 0)
}

// Active is how many runs are queued or running.
func (d *Data) Active() int {
	if d == nil {
		return 0
	}

	n := 0

	for _, r := range d.Runs {
		if r.Live() {
			n++
		}
	}

	return n
}

// Foreground reports whether a run the main session waits on is queued or running, which ctrl+b can move to the
// background.
func (d *Data) Foreground() bool {
	return d != nil && slices.ContainsFunc(d.Runs, func(r Run) bool { return r.Live() && !r.Background })
}

// Summary is the sidebar's first line: "mode plan · 1 running", "mode default · 3 runs" or "no runs".
func (d *Data) Summary() string {
	line := "mode " + d.Mode

	switch active := d.Active(); {
	case active > 0:
		line += " " + style.DetailSeparator + " " + strconv.Itoa(active) + " running"
	case len(d.Runs) > 0:
		line += " " + style.DetailSeparator + " " + Plural(len(d.Runs), "run")
	default:
	}

	return line
}

// Primaries are the modes the main session can switch to.
func (d *Data) Primaries() []Mode {
	var out []Mode

	for _, m := range d.Modes {
		if m.Primary() {
			out = append(out, m)
		}
	}

	return out
}

// Primary reports whether the main session can switch to the mode.
func (m Mode) Primary() bool { return m.Role == "primary" || m.Role == "all" }

// Subagent reports whether a subagent can run the mode.
func (m Mode) Subagent() bool { return m.Role != "primary" }

// Live reports whether the run is queued or running, so it can be stopped.
func (r Run) Live() bool { return r.Status == Queued || r.Status == Running }

// Elapsed is the time the run took, or has taken so far; zero for a run that has not started.
func (r Run) Elapsed(now time.Time) time.Duration {
	switch {
	case r.Started <= 0:
		return 0
	case r.Ended > 0:
		return max(time.UnixMilli(r.Ended).Sub(time.UnixMilli(r.Started)), 0)
	default:
		return max(now.Sub(time.UnixMilli(r.Started)), 0)
	}
}

const (
	markCell    = 2
	idMin       = 8
	roleMin     = 7 // "primary"
	columnShare = 4 // a measured column takes at most a quarter of the row
	activeMark  = "active"
	timeCell    = 7 // "1h05m"
	tokCell     = 7 // "12.3k"
	statCell    = 8 // "running"
)

const (
	noRuns   = "No subagents yet. The agent tool starts one, or mention a subagent mode with @ in the prompt."
	noModes  = "pig-agents did not report. It lists the modes it reads from ~/.pig/agent/agents and .pi/agents."
	emptyDim = style.FgMostSubtle
)

// listLines is the list page: the runs newest first, then the modes.
func (v *View) listLines(palette style.Palette, text, hover int) layout {
	var l layout

	items := v.items()
	v.Cursor = min(max(v.Cursor, 0), max(len(items)-1, 0))

	put := func(line string, item int) {
		if item >= 0 {
			l.itemLine = append(l.itemLine, len(l.lines))
		}

		l.lines = append(l.lines, line)
		l.rowAt = append(l.rowAt, dialog.ItemID(item))
	}

	put(dialog.SectionHeader(palette, "Subagents", text), -1)

	if len(v.Data.Runs) == 0 {
		for _, line := range wrapped(palette, emptyDim, noRuns, text) {
			put(line, -1)
		}
	}

	modesHeader := false
	cols := v.columns(text - markCell)

	for i, it := range items {
		if !it.isRun && !modesHeader {
			modesHeader = true

			put("", -1)
			put(dialog.SectionHeader(palette, "Agents", text), -1)
		}

		put(v.row(palette, it, text, cols, i == v.Cursor, i == hover), i)
	}

	if len(v.Data.Modes) == 0 {
		put("", -1)

		for _, line := range wrapped(palette, emptyDim, noModes, text) {
			put(line, -1)
		}
	}

	return l
}

// columns are the widths of the list's text columns, measured from what they hold so a long name such as
// "investigate" widens its column for every row instead of pushing its own row out of line. Each is capped so the
// description keeps room.
type columns struct{ id, name, role int }

func (v *View) columns(room int) columns {
	c := columns{id: idMin, name: idMin, role: roleMin}

	for _, r := range v.Data.Runs {
		c.id = max(c.id, ansi.StringWidth(r.ID))
	}

	for _, m := range v.Data.Modes {
		c.name = max(c.name, ansi.StringWidth(m.Name))
		c.role = max(c.role, ansi.StringWidth(m.Role))
	}

	limit := max(idMin, room/columnShare)

	return columns{id: min(c.id, limit), name: min(c.name, limit), role: min(c.role, limit)}
}

// row is one run or one mode, the focus mark first.
func (v *View) row(palette style.Palette, it item, text int, cols columns, focused, hovered bool) string {
	var row string
	if it.isRun {
		row = v.runRow(palette, it.run, text-markCell, cols.id)
	} else {
		row = modeRow(palette, it.mode, text-markCell, cols)
	}

	return dialog.HighlightRow(palette, "  "+row, text, focused, hovered)
}

// runRow is "● id  task  status  tokens  time", the task taking the room the columns leave; idWidth keeps the columns
// aligned when run ids differ in length.
func (v *View) runRow(palette style.Palette, r Run, room, idWidth int) string {
	status := palette.Fg(style.Status(r.Status).Token, dialog.PadRight(r.Status, statCell))
	tokens := palette.Fg(style.FgMoreSubtle, dialog.PadLeft(Tokens(r.Tokens), tokCell))
	elapsed := palette.Fg(style.FgMoreSubtle, dialog.PadLeft(elapsedText(v, r), timeCell))
	id := palette.Fg(style.FgSubtle, dialog.PadRight(dialog.Cut(r.ID, idWidth), idWidth))

	fixed := 2 + idWidth + 1 + statCell + 1 + tokCell + 1 + timeCell + 1
	task := dialog.PadRight(dialog.Cut(r.Description, max(room-fixed, 0)), max(room-fixed, 0))

	spec := style.Status(r.Status)

	return palette.Fg(spec.Token, spec.Glyph) + " " + id + " " + palette.Fg(style.FgBase, task) +
		" " + status + " " + tokens + " " + elapsed
}

func elapsedText(v *View, r Run) string {
	if r.Started <= 0 {
		return ""
	}

	return format.Duration(r.Elapsed(v.Now))
}

// modeRow is "name  role  description  active": the name and role columns as wide as cols says for every mode, and
// the active mark at the right edge, so the descriptions start in one column.
func modeRow(palette style.Palette, m Mode, room int, cols columns) string {
	name := palette.Fg(style.FgBase, dialog.PadRight(dialog.Cut(m.Name, cols.name), cols.name))
	role := palette.Fg(style.FgMoreSubtle, dialog.PadRight(dialog.Cut(m.Role, cols.role), cols.role))
	active := ""

	if m.Active {
		active = " " + palette.Fg(style.Success, activeMark)
	}

	descRoom := max(room-cols.name-1-cols.role-1-ansi.StringWidth(active), 0)
	desc := dialog.Cut(m.Description, descRoom)

	if active != "" {
		desc = dialog.PadRight(desc, descRoom)
	}

	return name + " " + role + " " + palette.Fg(style.FgMoreSubtle, desc) + active
}

// hits names the item rows in view; a detail page has none.
func (v *View) hits(l layout) *dialog.ListHit {
	if v.Detailed() {
		return nil
	}

	return v.Hits(l.rowAt)
}

// Plural is "1 run" or "2 runs".
func Plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(n) + " " + noun + "s"
}

// Tokens is a token count as 512, 12.3k or 1.2M; "" for none.
func Tokens(n int) string {
	if n <= 0 {
		return ""
	}

	return format.Tokens(n)
}

// ModelName is the model without its provider, "default" when the run inherits it, with the thinking level after a dot.
func ModelName(model, thinking string) string {
	if i := strings.LastIndex(model, "/"); i >= 0 {
		model = model[i+1:]
	}

	if model == "" {
		model = "default"
	}

	if thinking != "" && thinking != "off" {
		model += style.DetailSeparator + modelpicker.Capitalise(thinking)
	}

	return model
}
