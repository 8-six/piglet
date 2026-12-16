// Package checkpoints is the Checkpoints overlay and the crush-checkpoints report behind it.
package checkpoints

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	udiff "github.com/aymanbagabas/go-udiff"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/format"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/style"
	"github.com/8-six/pig-crush/frontend/truncate"
)

// View is the Checkpoints overlay. The zero value is ready; Open resets it.
type View struct {
	dialog.Pane // the page scrolls; Scroll, Page, Top and Bottom are its keys

	Data Data
	Now  time.Time
	// Cursor is the index into the items: the checkpoints, then the undone ones.
	Cursor int

	depth    dialog.Depth // the file list of one checkpoint is one level down, the diff of one file two
	focus    int          // id of the checkpoint whose files show
	file     int          // index of the focused file on the file list
	diff     []string     // the lines of the diff page, nil while it does not show
	diffPath string       // the file the diff page shows
}

// item is a row that takes the focus: a checkpoint, or an undone one.
type item struct {
	cp     Checkpoint
	undone bool
}

const (
	pad      = 1
	barCells = 1 // the scrollbar column
)

// Open starts on the list page with the newest checkpoint focused.
func (v *View) Open() {
	*v = View{Data: v.Data, Now: v.Now}
	v.Follow()
}

// Detailed reports whether the file list of one checkpoint shows.
func (v *View) Detailed() bool { return v.depth.Deep() }

// Target is the id of the checkpoint a Restore acts on: the focused one, or the one whose files show.
func (v *View) Target() int {
	if v.Detailed() {
		return v.focus
	}

	if it, ok := v.current(); ok {
		return it.cp.ID
	}

	return 0
}

// Render draws the overlay centred in area; hover is the index of the row under the pointer, -1 for none.
func (v *View) Render(palette style.Palette, area dialog.Area, hover int) dialog.Block {
	width, height := dialog.Size(area)
	text := max(1, width-dialog.BorderCells-pad*2-barCells)

	if _, _, ok := v.Data.ByID(v.focus); v.Detailed() && !ok {
		v.depth.Reset() // the checkpoint is gone: a newer undo or a prompt dropped it
		v.diff, v.diffPath = nil, ""
	}

	var layout layout

	switch {
	case v.Diffing():
		layout = v.diffLines(palette, text)
	case v.Detailed():
		layout = v.detailLines(palette, text, hover)
	default:
		layout = v.listLines(palette, text, hover)
	}

	v.Fit(len(layout.lines), height)
	v.Reveal(layout.itemLine, v.focusIndex())

	lines := dialog.Render(palette, width, dialog.Frame{
		Title: "Checkpoints", Meta: v.titleInfo(palette), Parts: v.Visible(palette, layout.lines, text, pad),
		Help: dialog.HelpLine(palette, v.hints(), width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y, List: v.hits(layout)}
}

// items are the rows that take the focus, in order: the checkpoints newest first, then the undone ones.
func (v *View) items() []item {
	out := make([]item, 0, len(v.Data.Checkpoints)+len(v.Data.Undone))

	for _, cp := range v.Data.Checkpoints {
		out = append(out, item{cp: cp})
	}

	for _, cp := range v.Data.Undone {
		out = append(out, item{cp: cp, undone: true})
	}

	return out
}

func (v *View) current() (item, bool) {
	items := v.items()
	if len(items) == 0 {
		return item{}, false
	}

	return items[min(max(v.Cursor, 0), len(items)-1)], true
}

func (v *View) activate() {
	it, ok := v.current()
	if !ok {
		return
	}

	v.focus = it.cp.ID
	v.file = 0
	v.Restart()
	v.depth.Push()
}

// back leaves the diff page or the file list, and reports true on the list page, where esc closes the overlay.
func (v *View) back() (closed bool) {
	if v.depth.Back() {
		return true
	}

	v.diff, v.diffPath = nil, ""
	v.Restart()

	return false
}

// focusIndex is the focused item of the page: the checkpoint on the list, the file on the file list, none on a diff.
func (v *View) focusIndex() int {
	switch {
	case v.Diffing():
		return -1
	case v.Detailed():
		return v.file
	default:
		return v.Cursor
	}
}

// titleInfo is the count and size right of the title.
func (v *View) titleInfo(palette style.Palette) string {
	if v.Diffing() {
		return " " + palette.Fg(style.FgMostSubtle, v.diffPath)
	}

	if !v.Data.Enabled || v.Data.Count() == 0 {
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

// cut is s cut to width cells.
func cut(s string, width int) string { return truncate.End(s, width) }

const keyWidth = 8

// detailLines is the page of one checkpoint: its prompt, time, count and size, then one row per file with what was done
// to it.
func (v *View) detailLines(palette style.Palette, text, hover int) layout {
	cp, undone, ok := v.Data.ByID(v.focus)
	if !ok {
		return layout{}
	}

	state := ""
	if undone {
		state = " (undone, r redoes the first undone one)"
	}

	var l layout

	header := []string{
		dialog.KeyValue(palette, "Prompt", cut(cp.Label, text-keyWidth-1), keyWidth),
		dialog.KeyValue(palette, "Time", Clock(cp.Time)+ageSuffix(cp, v), keyWidth),
		dialog.KeyValue(palette, "Files",
			Plural(len(cp.Files), "file")+" "+style.DetailSeparator+" "+Size(cp.Size)+state, keyWidth),
		"",
		dialog.SectionHeader(palette, "Files", text),
	}

	for _, line := range header {
		l.put(line, -1)
	}

	v.file = min(max(v.file, 0), max(len(cp.Files)-1, 0))
	v.fileRows(&l, palette, cp, text, hover)

	return l
}

// put appends one detail row and records the item it focuses, when item is non-negative.
func (l *layout) put(line string, item int) {
	if item >= 0 {
		l.itemLine = append(l.itemLine, len(l.lines))
	}

	l.lines = append(l.lines, line)
	l.rowAt = append(l.rowAt, dialog.ItemID(item))
}

// fileRows draws one row per file.
func (v *View) fileRows(l *layout, palette style.Palette, cp Checkpoint, text, hover int) {
	width := 0
	for _, f := range cp.Files {
		width = max(width, len(f.Change))
	}

	for i, f := range cp.Files {
		size := Size(f.Size)

		room := text - focusMarkWidth - 2 - width - 1 - 1 - ansi.StringWidth(size)

		path := palette.Fg(style.FgBase, dialog.PadRight(cut(f.Path, room), max(room, 1)))
		change := palette.Fg(changeToken(f.Change), dialog.PadRight(f.Change, width))

		row := palette.Fg(changeToken(f.Change), style.StatusDot) + " " + change + " " + path + " " +
			palette.Fg(style.FgMoreSubtle, size)
		l.put(dialog.HighlightRow(palette, "  "+row, text, i == v.file, i == hover), i)
	}
}

func ageSuffix(cp Checkpoint, v *View) string {
	if age := ageText(cp, v); age != "" {
		return " (" + age + ")"
	}

	return ""
}

// changeToken is the colour of a kind of change; the glyph is the same for all.
func changeToken(change string) style.Token {
	switch change {
	case "created":
		return style.Success
	case "modified":
		return style.Warning
	case "deleted":
		return style.Error
	default:
		return style.FgMostSubtle
	}
}

// Diffing reports whether the diff page of one file shows.
func (v *View) Diffing() bool { return v.depth.Level() > 1 }

// DiffTarget is the focused file of the file list, for the diff page.
func (v *View) DiffTarget() (File, bool) {
	cp, _, ok := v.Data.ByID(v.focus)
	if !v.Detailed() || v.Diffing() || !ok || v.file < 0 || v.file >= len(cp.Files) {
		return File{}, false
	}

	return cp.Files[v.file], true
}

// ShowDiff opens the diff page of the focused file with the lines [ReadDiff] made.
func (v *View) ShowDiff(path string, lines []string) {
	v.diff, v.diffPath = lines, path
	v.Rewind()
	v.depth.Push()
}

// ClickFile focuses the file at index on the file list and reports whether there is one, to open its diff.
func (v *View) ClickFile(index int) bool {
	cp, _, ok := v.Data.ByID(v.focus)
	if !v.Detailed() || v.Diffing() || !ok || index < 0 || index >= len(cp.Files) {
		return false
	}

	v.file = index

	return true
}

// diffReadLimit is the largest kept content the diff page reads, in bytes.
const diffReadLimit = 1 << 20

// The lines the diff page shows instead of a diff.
const (
	noDiffIncomplete = "The content the agent left was not recorded, so there is nothing to compare."
	noDiffBinary     = "Binary file: no text diff."
	noDiffSame       = "No changes."
)

// errTooLarge reports kept content larger than diffReadLimit.
var errTooLarge = errors.New("too large to diff")

// ReadDiff is the line-numbered display diff of what the prompt did to f, from the kept contents, one line per
// element, without unified-diff file or hunk headers.
func ReadDiff(f File) ([]string, error) {
	if f.Incomplete {
		return []string{noDiffIncomplete}, nil
	}

	before, err := readKept(f.Before)
	if err != nil {
		return nil, err
	}

	after, err := readKept(f.After)
	if err != nil {
		return nil, err
	}

	if bytes.IndexByte(before, 0) >= 0 || bytes.IndexByte(after, 0) >= 0 {
		return []string{noDiffBinary}, nil
	}

	text := udiff.Unified("a/"+f.Path, "b/"+f.Path, string(before), string(after))
	if text == "" {
		return []string{noDiffSame}, nil
	}

	return displayDiff(strings.Split(strings.TrimRight(text, "\n"), "\n"), before, after), nil
}

// displayDiff turns a unified diff into the line-numbered rows an Edit card shows: the context, removed and added
// lines with their old or new line numbers, and an ellipsis between hunks; file and hunk headers are dropped.
func displayDiff(unified []string, before, after []byte) []string {
	width := len(strconv.Itoa(max(strings.Count(string(before), "\n"), strings.Count(string(after), "\n")) + 1))
	rows := make([]string, 0, len(unified))
	oldLine, newLine, hunks := 0, 0, 0

	for _, line := range unified {
		if oldStart, newStart, ok := hunkHeader(line); ok {
			if hunks > 0 {
				rows = append(rows, " "+strings.Repeat(" ", width)+" ...")
			}

			oldLine, newLine, hunks = oldStart, newStart, hunks+1

			continue
		}

		if hunks == 0 || line == "" || strings.HasPrefix(line, "\\") {
			continue
		}

		content := line[1:]
		marker := line[:1]

		switch marker {
		case "+":
			rows = append(rows, fmt.Sprintf("+%*d %s", width, newLine, content))
			newLine++
		case "-":
			rows = append(rows, fmt.Sprintf("-%*d %s", width, oldLine, content))
			oldLine++
		default:
			rows = append(rows, fmt.Sprintf(" %*d %s", width, newLine, content))
			oldLine++
			newLine++
		}
	}

	return rows
}

// hunkHeader reads the starts of a unified diff hunk header, "@@ -1,2 +1,2 @@".
func hunkHeader(line string) (oldStart, newStart int, ok bool) {
	fields := strings.Fields(line)
	if len(fields) < 3 || fields[0] != "@@" {
		return 0, 0, false
	}

	oldPart, hasOld := strings.CutPrefix(fields[1], "-")
	if !hasOld {
		return 0, 0, false
	}

	newPart, hasNew := strings.CutPrefix(fields[2], "+")
	if !hasNew {
		return 0, 0, false
	}

	oldNumber, _, _ := strings.Cut(oldPart, ",")
	newNumber, _, _ := strings.Cut(newPart, ",")

	oldStart, oldErr := strconv.Atoi(oldNumber)
	newStart, newErr := strconv.Atoi(newNumber)

	return oldStart, newStart, oldErr == nil && newErr == nil
}

// readKept reads the kept content at path; no path is a file that did not exist, so it is empty.
func readKept(path string) ([]byte, error) {
	if path == "" {
		return nil, nil
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("read the kept content: %w", err)
	}

	if info.Size() > diffReadLimit {
		return nil, fmt.Errorf("%w: %s", errTooLarge, Size(info.Size()))
	}

	data, err := os.ReadFile(path) //nolint:gosec // a blob path crush-checkpoints reported
	if err != nil {
		return nil, fmt.Errorf("read the kept content: %w", err)
	}

	return data, nil
}

// tabCells is how wide a tab is drawn on the diff page.
const tabCells = 4

// diffLines is the diff page: added lines in the diff's added colour, removed ones in its removed colour and context
// plain, using the same display-diff rows as an Edit card.
func (v *View) diffLines(palette style.Palette, text int) layout {
	lines := make([]string, 0, len(v.diff))

	for _, line := range v.diff {
		token := style.DiffContext

		switch {
		case strings.HasPrefix(line, "+"):
			token = style.DiffAdded
		case strings.HasPrefix(line, "-"):
			token = style.DiffRemoved
		default:
		}

		line = strings.ReplaceAll(line, "\t", strings.Repeat(" ", tabCells))
		lines = append(lines, palette.Fg(token, cut(line, text)))
	}

	return layout{lines: lines}
}

// Action is what the frontend does after a key in the overlay.
type Action int

// The actions of [View.Key].
const (
	None Action = iota
	Close
	Undo
	Redo
	Restore
	// Diff asks the frontend to read the focused file's diff and open it with [View.ShowDiff].
	Diff
)

//nolint:gochecknoglobals // fixed hints
var (
	hintFiles   = dialog.Hint{Key: dialog.KeyEnter, Desc: "files"}
	hintDiff    = dialog.Hint{Key: dialog.KeyEnter, Desc: "diff"}
	hintRestore = dialog.Hint{Key: "s", Desc: "restore"}
	hintUndo    = dialog.Hint{Key: "u", Desc: "undo"}
	hintRedo    = dialog.Hint{Key: "r", Desc: "redo"}

	listHints        = []dialog.Hint{dialog.HintChoose, hintFiles, hintRestore, hintUndo, hintRedo, dialog.HintClose}
	undoneHints      = []dialog.Hint{dialog.HintChoose, hintFiles, hintUndo, hintRedo, dialog.HintClose}
	detailHints      = []dialog.Hint{dialog.HintChoose, hintDiff, hintRestore, hintUndo, hintRedo, dialog.HintBack}
	undoneDetailHint = []dialog.Hint{dialog.HintChoose, hintDiff, hintUndo, hintRedo, dialog.HintBack}
	diffHints        = []dialog.Hint{dialog.HintScroll, dialog.HintPages, dialog.HintBack}
)

// Click focuses the row at index and opens its files.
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

	return v.command(cmd), true
}

// plain handles a printable key: the actions, q to leave and the reading keys.
func (v *View) plain(text string) Action {
	switch text {
	case "q":
		if v.back() {
			return Close
		}
	case "u":
		return Undo
	case "r":
		return Redo
	case "s":
		if v.canRestore() {
			return Restore
		}
	default:
		return v.command(dialog.ReadingCommand(text))
	}

	return None
}

// canRestore reports whether the target is a checkpoint an undo can restore, not an undone one.
func (v *View) canRestore() bool {
	if v.Detailed() {
		_, undone, ok := v.Data.ByID(v.focus)

		return ok && !undone
	}

	it, ok := v.current()

	return ok && !it.undone
}

// command acts on a move or select; on the file list, select asks for the focused file's diff.
func (v *View) command(cmd dialog.Command) Action {
	switch {
	case v.Diffing():
		v.scrollDetail(cmd)
	case v.Detailed():
		return v.fileCommand(cmd)
	default:
		v.listCommand(cmd)
	}

	return None
}

func (v *View) listCommand(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moves and select act on the list
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		v.Cursor = max(dialog.Step(len(v.items()), v.Cursor, cmd), 0)
		v.Follow()
	case dialog.CmdSelect, dialog.CmdRight:
		v.activate()
	default:
	}
}

// fileCommand moves the focus over the files, scrolls by pages, and asks for the diff on select.
func (v *View) fileCommand(cmd dialog.Command) Action {
	cp, _, _ := v.Data.ByID(v.focus)

	switch cmd { //nolint:exhaustive // the moves, the pages and select act on the file list
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdTop, dialog.CmdBottom:
		v.file = max(dialog.Step(len(cp.Files), v.file, cmd), 0)
		v.Follow()
	case dialog.CmdSelect, dialog.CmdRight:
		if _, ok := v.DiffTarget(); ok {
			return Diff
		}
	default:
		v.scrollDetail(cmd)
	}

	return None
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
	case dialog.CmdLeft:
		v.back()
	default:
	}
}

// hints are the footer keys of the page; restore shows only where it can act.
func (v *View) hints() []dialog.Hint {
	switch {
	case v.Diffing():
		return diffHints
	case v.Detailed() && v.canRestore():
		return detailHints
	case v.Detailed():
		return undoneDetailHint
	case v.canRestore():
		return listHints
	default:
		return undoneHints
	}
}

// Data is the report. Times are Unix milliseconds, sizes are bytes. The zero value is no report.
type Data struct {
	Enabled bool     `json:"enabled"`
	Tools   []string `json:"tools"`
	// Checkpoints are the turns an undo can restore, newest first; Older counts those the report left out.
	Checkpoints []Checkpoint `json:"checkpoints"`
	Older       int          `json:"older,omitempty"`
	// Undone are the turns a redo can reapply, in the order redo takes them.
	Undone []Checkpoint `json:"undone"`
	Size   int64        `json:"size"`
}

// Checkpoint is the files one prompt changed.
type Checkpoint struct {
	ID    int    `json:"id"`
	Label string `json:"label"`
	Time  int64  `json:"time"`
	Size  int64  `json:"size"`
	Files []File `json:"files"`
}

// File is one file of a checkpoint; Change is created, modified, deleted or unchanged.
type File struct {
	Path   string `json:"path"`
	Change string `json:"change"`
	Size   int64  `json:"size"`
	// Incomplete means the content the agent left was not recorded, so the checkpoint cannot be restored.
	Incomplete bool `json:"incomplete,omitempty"`
	// Before and After are the paths of the kept contents before the prompt and as the agent left the file; "" for a
	// file that did not exist or content that was not recorded. The diff page reads them.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// Shown reports whether there is anything to list: the sidebar section appears with the first checkpoint.
func (d *Data) Shown() bool { return d != nil && d.Enabled && len(d.Checkpoints)+len(d.Undone) > 0 }

// Count is the number of checkpoints an undo can restore, including those the report left out.
func (d *Data) Count() int {
	if d == nil {
		return 0
	}

	return len(d.Checkpoints) + d.Older
}

// ByID is the checkpoint with that id among the listed and the undone ones, and whether it is undone.
func (d *Data) ByID(id int) (cp Checkpoint, undone, ok bool) {
	if d == nil {
		return Checkpoint{}, false, false
	}

	for _, c := range d.Checkpoints {
		if c.ID == id {
			return c, false, true
		}
	}

	for _, c := range d.Undone {
		if c.ID == id {
			return c, true, true
		}
	}

	return Checkpoint{}, false, false
}

// Summary is the sidebar's first line: "3 checkpoints · 12.0 KiB", and "· 1 undone" when a redo is waiting.
func (d *Data) Summary() string {
	line := Plural(d.Count(), "checkpoint") + " " + style.DetailSeparator + " " + Size(d.Size)

	if n := len(d.Undone); n > 0 {
		line += " " + style.DetailSeparator + " " + strconv.Itoa(n) + " undone"
	}

	return line
}

const (
	idMin    = 3 // "#12"
	ageWidth = 7 // "42s ago"
	sizeCell = 9 // "123.4 KiB"
	fileCell = 8 // "100 files"
	labelMin = 12
)

const (
	focusMarkWidth = 2 // the focus glyph and a space, or two spaces

	checkpointsOff = "Checkpoints are off, or crush-checkpoints did not report. " +
		"Turn them on in the Checkpoints page of /settings."
	noCheckpoints = "No checkpoints yet. Each file the agent edits or writes is kept here, per prompt, before it changes."
)

// message is the page when there is nothing to list, in words.
func (v *View) message() string {
	switch {
	case !v.Data.Enabled && len(v.Data.Tools) == 0 && v.Data.Count() == 0:
		return checkpointsOff
	case v.Data.Count() == 0:
		return noCheckpoints
	default:
		return ""
	}
}

// listLines is the list page: the checkpoints newest first, then the undone ones a redo can reapply.
func (v *View) listLines(palette style.Palette, text, hover int) layout {
	var l layout

	if msg := v.message(); msg != "" && len(v.items()) == 0 {
		l.lines = dialog.Wrap(palette, style.FgMostSubtle, msg, text)

		return l
	}

	items := v.items()
	v.Cursor = min(max(v.Cursor, 0), max(len(items)-1, 0))

	put := func(line string, item int) {
		if item >= 0 {
			l.itemLine = append(l.itemLine, len(l.lines))
		}

		l.lines = append(l.lines, line)
		l.rowAt = append(l.rowAt, dialog.ItemID(item))
	}

	cols := v.columns(items, text)
	undoneHeader := false

	if len(v.Data.Checkpoints) > 0 && len(v.Data.Undone) > 0 {
		put(dialog.SectionHeader(palette, "Checkpoints", text), -1)
	}

	for i, it := range items {
		if it.undone && !undoneHeader {
			undoneHeader = true

			if i > 0 {
				put("", -1)
			}

			put(dialog.SectionHeader(palette, "Undone", text), -1)
		}

		put(v.row(palette, it, cols, text, i == v.Cursor, i == hover), i)
	}

	if v.Data.Older > 0 {
		put("", -1)
		put(palette.Fg(style.FgMostSubtle, "And "+Plural(v.Data.Older, "older checkpoint")+" not listed"), -1)
	}

	return l
}

// columns are the widths the rows share: the id, the age, the file count and the size.
type columns struct{ id, age, files, size int }

func (v *View) columns(items []item, text int) columns {
	c := columns{id: idMin}

	for _, it := range items {
		c.id = max(c.id, len(strconv.Itoa(it.cp.ID))+1)
	}

	// The label keeps labelMin cells; the columns are added in the order they matter, each with its gap.
	room := text - focusMarkWidth - c.id - 1 - labelMin

	for _, col := range []struct {
		width int
		set   *int
	}{{ageWidth, &c.age}, {fileCell, &c.files}, {sizeCell, &c.size}} {
		if room >= col.width+1 {
			*col.set = col.width
			room -= col.width + 1
		}
	}

	return c
}

// row is one checkpoint: the focus mark, #id, its age, the prompt, then the file count and the size, the last columns
// dropping first on a narrow overlay.
func (v *View) row(palette style.Palette, it item, c columns, text int, focused, hovered bool) string {
	main, dim, id := style.FgBase, style.FgMoreSubtle, style.FgSubtle

	if it.undone {
		main, dim, id = style.FgMostSubtle, style.FgMostSubtle, style.FgMostSubtle
	}

	parts := []string{palette.Fg(id, dialog.PadRight("#"+strconv.Itoa(it.cp.ID), c.id))}
	room := text - focusMarkWidth - c.id - 1

	if c.age > 0 {
		parts = append(parts, palette.Fg(dim, dialog.PadRight(ageText(it.cp, v), c.age)))
		room -= c.age + 1
	}

	if c.files > 0 {
		room -= c.files + 1
	}

	if c.size > 0 {
		room -= c.size + 1
	}

	parts = append(parts, palette.Fg(main, dialog.PadRight(cut(it.cp.Label, room), room)))

	if c.files > 0 {
		parts = append(parts, palette.Fg(dim, dialog.PadLeft(Plural(len(it.cp.Files), "file"), c.files)))
	}

	if c.size > 0 {
		parts = append(parts, palette.Fg(dim, dialog.PadLeft(Size(it.cp.Size), c.size)))
	}

	return dialog.HighlightRow(palette, "  "+strings.Join(parts, " "), text, focused, hovered)
}

func ageText(cp Checkpoint, v *View) string {
	age := Age(cp.Time, v.Now)

	switch age {
	case "":
		return ""
	case "now":
		return "just now"
	default:
		return age + " ago"
	}
}

// hits names the item rows in view; the diff page has none.
func (v *View) hits(l layout) *dialog.ListHit {
	if v.Diffing() {
		return nil
	}

	return v.Hits(l.rowAt)
}

// Plural is "1 file" or "2 files".
func Plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(n) + " " + noun + "s"
}

// Size is a byte count with format.Bytes: 512 B, 1.5 KiB or 3.2 MiB.
func Size(n int64) string { return format.Bytes(n) }

// Age is the time since ms (Unix milliseconds) as "now", "42s", "3m", "2h" or "5d"; "" for an unknown time.
func Age(ms int64, now time.Time) string {
	if ms <= 0 {
		return ""
	}

	d := max(now.Sub(time.UnixMilli(ms)), 0)

	switch {
	case d < 10*time.Second:
		return "now"
	case d < time.Minute:
		return strconv.Itoa(int(d/time.Second)) + "s"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + "m"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d/time.Hour)) + "h"
	default:
		return strconv.Itoa(int(d/(24*time.Hour))) + "d" //nolint:mnd // a day
	}
}

// Clock is ms as a local date and time, "2026-12-06 14:03:09"; "" for an unknown time.
func Clock(ms int64) string {
	if ms <= 0 {
		return ""
	}

	return time.UnixMilli(ms).Format(time.DateTime)
}
