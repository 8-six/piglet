// Package frontend is Truffle's frontend member: the Crush layout PiG fuses into the Piglet Binary.
package frontend

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"

	"github.com/8-six/truffle/frontend/agents"
	"github.com/8-six/truffle/frontend/chat"
	"github.com/8-six/truffle/frontend/ctxwindow"
	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/editor"
	"github.com/8-six/truffle/frontend/keybinds"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/layout"
	"github.com/8-six/truffle/frontend/modelpicker"
	"github.com/8-six/truffle/frontend/prune"
	"github.com/8-six/truffle/frontend/quota"
	"github.com/8-six/truffle/frontend/report"
	"github.com/8-six/truffle/frontend/sessions"
	"github.com/8-six/truffle/frontend/settings"
	"github.com/8-six/truffle/frontend/sidebar"
	"github.com/8-six/truffle/frontend/skills"
	"github.com/8-six/truffle/frontend/states"
	"github.com/8-six/truffle/frontend/style"
	"github.com/8-six/truffle/frontend/truncate"
	"github.com/8-six/truffle/frontend/working"
)

type truffle struct{}

// Frontend is the factory PiG calls.
func Frontend() fe.Frontend {
	return truffle{}
}

// Open starts the Truffle session on the alternate screen.
func (truffle) Open(env fe.Env) (fe.Session, error) {
	return newSession(env), nil
}

const (
	defaultRows = 24 // until the terminal reports its size

	// A key PiG has not yet answered with a frame still counts as typed text: a "?" that follows it is text too.
	typedWindow = 300 * time.Millisecond

	// The kitty keyboard flag stack is per screen, so PiG's push on the main screen does not reach this alternate one.
	pushKeyboard = "\x1b[>7u"
	popKeyboard  = "\x1b[<u"

	enterScreen = "\x1b[?1049h\x1b[?25l\x1b[2J" + pushKeyboard + enableMouse
	leaveScreen = disableMouse + popKeyboard + "\x1b[?25h\x1b[?1049l"
)

type session struct {
	env fe.Env

	mu                sync.Mutex // guards every field below; PiG's owner loop and the resize goroutine both paint
	dock, overlay     nodes
	dockArea          layout.Rect // where the editor sits this frame, which a docked overlay takes over
	chat              chat.Chat
	bar               sidebar.Sidebar
	hot               hotMap // every clickable run of the last frame
	live              liveState
	foot              fe.Footer // the last footer PiG sent; an extension overlay replaces the dock that carries it
	mouse             mouseState
	modal             dialog.Modal
	skill             skills.View
	keysView          keybinds.View
	ctx               ctxwindow.View
	quota             quota.View
	pruned            prune.Restore
	todos             todoView
	agents            agents.View
	sessions          sessionList
	reportView        report.View
	viewer            viewerKind // the full-screen viewer showing, one at a time
	compact           bool       // the last frame had no sidebar
	sidebarFocused    bool       // the sidebar's focus mode keeps its scrollbar visible
	typedAt           time.Time  // when a key last went to PiG's editor, before any frame could show it
	redo              redoState
	sel               composerSel
	picker            pickerState
	fedUntil          time.Time  // until when plain keys are the ones PiG fed for an action
	choose            chooser    // the model or thinking overlay
	localSettings     bool       // the frontend's own settings dialog shows (no PiG node behind it)
	reportOverlay     string     // overlay id of the extension report screen taken over by a frontend viewer
	reportViewer      viewerKind // viewer that stands in for reportOverlay
	skipNative        string     // PiG selector our overlay does not take over (nothing to list) or has just closed
	hideNative        string     // PiG selector closed by our overlay, undrawn until its frame goes
	editorRow         int        // the dock row where the editor starts, as of the last frame
	md                style.Markdown
	theme             *fe.Theme
	pick              int // selects Crush's placeholder text; fixed for the run
	palette           style.Palette
	columns, rows     int
	painted           []string // rows as last written; nil forces a full redraw
	suspended, closed bool
	stopResize        func()
	stopLive          func()
	liveWake          chan struct{}        // wakes the live watcher after a session change
	tick              int                  // frame counter of the working indicator
	vgeo              variantGeo           // where the prototype layout put the composer
	workOpen          bool                 // the box layout shows the work card in place of the composer
	workPage          string               // the work page last open: pageAgents, pageJobs or pageTodos
	workSel           int                  // the cursor on the work page's list
	workDetail        bool                 // the work page shows the details of the item under the cursor
	lastAsk           dialog.Ask           // the call the last permission prompt asked about, for the reason after it
	jobSeen           map[string]time.Time // when each running background job was first seen
	dockHints         string               // the box layout's docked component's key row, shown under the box
	waitHints         []dialog.Hint        // the keys of the question in the composer's place, fitted under the box
	animating         bool                 // the frame ticker runs
	animDone          chan struct{}        // closed on Close to end the ticker
}

func newSession(env fe.Env) *session {
	s := &session{
		env: env, columns: env.Columns, rows: defaultRows,
		animDone: make(chan struct{}), liveWake: make(chan struct{}, 1),
	}
	s.pick = 0 // deterministic placeholder; tests and goldens stay stable
	s.refreshSize()

	if env.Out != nil {
		_, _ = io.WriteString(env.Out, enterScreen) // writes to a [strings.Builder] cannot fail
	}

	s.stopResize = s.watchResize()
	s.stopLive = s.watchLive()

	clock := time.NewTicker(clockInterval)

	go func() {
		defer clock.Stop()

		s.runClock(clock.C)
	}()

	return s
}

func (s *session) InputReady() {}

func (s *session) Columns() (main, dock int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.refreshSize()

	geo, _, _ := s.frame()

	if layoutVariant != "" {
		return geo.Chat.W, s.vgeo.composer.W
	}

	return geo.Chat.W, dockRect(geo).W
}

func (s *session) Apply(frame fe.Frame) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if frame.SessionFile != nil {
		switched := s.live.sessionFile != *frame.SessionFile
		s.live.sessionFile = *frame.SessionFile
		s.live.refresh(s.env.Getenv)

		if switched && s.live.state.UpdatedAt == 0 {
			s.wakeLive()
		}
	}

	s.applySettings()

	if frame.Theme != nil {
		s.palette = style.Resolve(frame.Theme)
		s.chat.SetTheme(frame.Theme)
		s.theme = frame.Theme
		s.skill.Reset()
	}

	for _, op := range frame.Ops {
		switch op.Region {
		case fe.RegionMain:
			s.surfaceWarning(op)
			s.chat.Apply(op)
		case fe.RegionDock:
			s.dock.apply(op)
		case fe.RegionOverlay:
			s.overlay.apply(op)
		default:
		}
	}

	s.adoptNative()
	s.adoptReport()
	s.noteUndo()
	s.typedAt = time.Time{}

	if ed, ok := editorNode(s.dock); ok {
		s.forgetSelection(ed)
	}

	s.refreshSize()
	s.syncAnimation()

	return s.paint()
}

// StructuredTranscript asks PiG for one AssistantTurn node per assistant message and Toast nodes for notices.
func (s *session) StructuredTranscript() fe.StructuredTranscriptOptions {
	return fe.StructuredTranscriptOptions{Toasts: true, AssistantTurns: true}
}

func (s *session) Suspend() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.suspended = true

	if s.env.Out != nil {
		_, _ = io.WriteString(s.env.Out, leaveScreen) // writes to a [strings.Builder] cannot fail
	}
}

func (s *session) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.suspended = false
	s.painted = nil

	if s.env.Out != nil {
		_, _ = io.WriteString(s.env.Out, enterScreen) // writes to a [strings.Builder] cannot fail
	}

	_ = s.paint() // a failed repaint is retried by the next one
}

func (s *session) Close() error {
	s.stopResize()
	s.stopLive()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil
	}

	s.closed = true

	close(s.animDone)

	if s.env.Out != nil && !s.suspended {
		_, _ = io.WriteString(s.env.Out, leaveScreen) // writes to a [strings.Builder] cannot fail
	}

	return nil
}

// hostSource is the Toast source of PiG's own notices.
const hostSource = "host"

// nextModeCommand is pig-agents' command that, without a mode name, switches to the next primary mode.
const nextModeCommand = "/agent"

// backgroundCommand is pig-agents' command that moves the subagents the main session waits on to the background.
const backgroundCommand = "/agent-bg"

// agentsTarget names the hot target of the sidebar's agents rows.
const agentsTarget = "agents"

// syncAgents gives the overlay the live file's report and the clock its times are counted against.
func (s *session) syncAgents() {
	if d := s.live.state.Agents; d != nil {
		s.agents.Data = *d
	} else {
		s.agents.Data = agents.Data{}
	}

	s.agents.Now = time.Now()
}

// openAgents shows the Agents overlay.
func (s *session) openAgents() {
	s.refreshLive()
	s.syncAgents()
	s.agents.Open()
	s.viewer = viewerAgents
	s.clearHover()
	s.mouse.clearSelection()
}

// agentsInput handles a key while the Agents overlay is open and reports whether it took it.
func (s *session) agentsInput(input string) bool {
	if keybinds.OpensAgents(input) {
		s.closeViewerAndOverlay()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	act, taken := s.agents.Key(input)
	if !taken {
		return false
	}

	command := ""

	switch act { //nolint:exhaustive // None does nothing
	case agents.Close:
		s.closeViewerAndOverlay()
	case agents.SwitchMode:
		command = "/agent " + s.agents.Target()
	case agents.StopRun:
		command = "/agent-stop " + s.agents.Target()
	default: // None, and a key that acts on nothing
	}

	if command != "" {
		s.closeViewerAndOverlay()
		s.sendCommand(command)
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// agentsClick opens the page of the clicked row.
func (s *session) agentsClick(at mousePoint) bool {
	index, err := strconv.Atoi(s.hotName(at, kindRow))
	if err != nil || s.agents.Detailed() {
		return false
	}

	s.agents.Click(index)

	return true
}

// workingNode is the indicator PiG mounted in the dock while something runs.
func workingNode(dock nodes) (fe.Working, bool) {
	for _, e := range dock {
		if w, ok := e.node.(fe.Working); ok {
			return w, true
		}
	}

	return fe.Working{}, false
}

// workingRow is the animated indicator row for the current frame, "" while PiG is idle.
func (s *session) workingRow() string {
	node, ok := workingNode(s.dock)
	if !ok {
		return ""
	}

	label := s.live.cfg.Label()
	if node.Kind != fe.WorkingAgent {
		label = strings.Join(strings.Fields(ansi.Strip(node.Message)), " ")
	}

	return working.Frame(s.palette, s.live.cfg.Animation(), label, s.tick)
}

// syncAnimation starts the frame ticker while PiG works with an animated preset.
func (s *session) syncAnimation() {
	if s.animating || s.closed || !isWorking(s.dock) || !working.Animated(s.live.cfg.Animation()) {
		return
	}

	s.animating = true

	go s.runAnimation()
}

func (s *session) runAnimation() {
	ticker := time.NewTicker(working.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-s.animDone:
			return
		case <-ticker.C:
			s.mu.Lock()

			if s.closed || !isWorking(s.dock) || !working.Animated(s.live.cfg.Animation()) {
				s.animating = false
				s.mu.Unlock()

				return
			}

			s.tick++
			_ = s.paint() // a failed repaint is retried by the next one
			s.mu.Unlock()
		}
	}
}

// blockAt is the image block under a cell of the editor pane.
func (s *session) blockAt(p pane, at mousePoint) (editor.Block, bool) {
	ed, ok := editorNode(s.dock)
	if p.id.kind != paneEditor || !ok || !s.live.cfg.ImageChips() {
		return editor.Block{}, false
	}

	row := at.Row - p.area.Y - s.editorRow - editor.TextRow(ed.Text)

	return editor.BlockAtCell(ed.Text, ed.Cursor, p.area.W, row, at.Col-p.area.X-editor.PromptWidth)
}

// hoverBlockAt sets the hovered block from the pointer and reports a change.
func (s *session) hoverBlockAt(at mousePoint) bool {
	next := 0

	if p, ok := s.paneAt(at); ok {
		if b, found := s.blockAt(p, at); found {
			next = b.From + 1
		}
	}

	if next == s.mouse.hoverBlock {
		return false
	}

	s.mouse.hoverBlock = next

	return true
}

// clickBlock selects the image block under a click as one unit, so backspace, delete or typing act on all of it.
func (s *session) clickBlock(p pane, at mousePoint) bool {
	b, ok := s.blockAt(p, at)
	ed, hasEditor := editorNode(s.dock)

	if !ok || !hasEditor || s.env.Edit == nil {
		return false
	}

	field := editor.FieldAt(ed.Text, b.To, b.From)
	field.Blocks = true
	field.Cursor, field.Anchor = b.RuneTo, b.RuneFrom
	s.applyField(ed.Text, field)

	return true
}

// The commands PiG itself runs to switch the model and the thinking level without opening anything.
const (
	modelCommand    = "/model "
	thinkingCommand = "/thinking "
	chooserID       = "truffle/choose"

	keyEnter  = "enter"
	keyEsc    = "esc"
	keyCancel = "cancel"
	starFrom  = 1 + dialog.RowGutter // cells from the overlay's left edge to the star: the border and the row's lead
)

// chooser is the overlay that lists the models or the thinking levels, opened from the sidebar.
type chooser struct {
	open     bool
	kind     string // modelpicker.PickModel, modelpicker.PickThinking or palettePick
	filter   editor.Field
	selected int    // index into the filtered entries
	native   string // id of PiG's own selector this overlay stands in for, or ""
}

// entries are the rows of the open overlay for the filter text.
func (s *session) entries() []modelpicker.Entry {
	list, query := s.chooseList(), s.choose.filter.String()

	switch s.choose.kind {
	case modelpicker.PickThinking:
		return list.LevelEntries(query)
	case palettePick:
		return paletteEntries(query, s.live.view().Commands)
	default:
		return modelRows(list.Entries(query))
	}
}

// modelRows inserts group labels without changing the model order used for cycling.
func modelRows(entries []modelpicker.Entry) []modelpicker.Entry {
	var rows []modelpicker.Entry

	group := ""

	for _, entry := range entries {
		next := entry.Detail
		if entry.Tag == modelpicker.PinnedTag {
			next = "Pinned"
		}

		if next != group {
			rows = append(rows, groupGap(rows)...)
			rows = append(rows, modelpicker.Entry{Title: next, Header: true})
			group = next
		}

		rows = append(rows, entry)
	}

	return rows
}

// chooseList is the live file's models with the pins of the settings file.
func (s *session) chooseList() modelpicker.List {
	list := modelpicker.List{}
	if state := s.live.state.Models; state != nil {
		list = *state
	}

	list.Pinned = s.live.cfg.PinnedModels

	return list
}

// openChooser opens the overlay for the model or the thinking level; without the extension's data it says so.
func (s *session) openChooser(kind string) {
	s.choose = chooser{open: true, kind: kind, filter: editor.NewField("")}
	s.choose.filter.Text = nil
	s.choose.filter.Cursor, s.choose.filter.Anchor = 0, 0

	entries := s.entries()
	if len(entries) == 0 {
		s.choose = chooser{}
		s.showLevelToast("No models to choose from yet", fe.ToastError)

		return
	}

	s.choose.selected = firstChoice(entries)
	for i, e := range entries {
		if e.Current {
			s.choose.selected = i
		}
	}

	s.mouse.clearSelection()
	s.clearHover()
}

// chooserRow is the row of one chooser entry: the model pins and puts the current check after the model id.
func chooserRow(kind string, e modelpicker.Entry, query string) dialog.Row {
	row := dialog.Row{Title: e.Title, Info: e.Info, Header: e.Header, Match: dialog.Matches(e.Title, query)}
	if kind == palettePick {
		row.Info = e.Detail
	}

	if e.Default {
		row.InfoTag = "default"
	}

	if kind != modelpicker.PickModel || e.Header {
		if e.Current {
			row.Note = style.Check
		}

		return row
	}

	row.Pin = dialog.PinOff
	if e.Tag == modelpicker.PinnedTag {
		row.Pin = dialog.PinOn
	}

	if e.Current {
		id, rest, _ := strings.Cut(e.Info, " ")
		row.Info = strings.TrimSpace(id + " " + style.Check + " " + rest)
	}

	return row
}

// chooserBlock draws the open overlay.
func (s *session) chooserBlock() dialog.Block {
	entries := s.entries()
	rows := make([]dialog.Row, len(entries))
	query := s.choose.filter.String()

	for i, e := range entries {
		rows[i] = chooserRow(s.choose.kind, e, query)
	}

	title, confirm := "Select model", "confirm"

	switch s.choose.kind {
	case modelpicker.PickThinking:
		title = "Reasoning Effort"
	case palettePick:
		title, confirm = "Commands", "run"
	default:
	}

	f := s.choose.filter
	hints := []dialog.Hint{dialog.HintChoose, {Key: keyEnter, Desc: confirm}, dialog.HintClose}

	if s.choose.kind == modelpicker.PickModel {
		hints = []dialog.Hint{dialog.HintChoose, {Key: keyEnter, Desc: confirm}, dialog.HintPin, dialog.HintClose}
	}

	return s.modal.Choose(s.palette, chooserID, dialog.Choice{
		Title: title, Rows: rows, Selected: min(s.choose.selected, len(rows)-1),
		Filter: dialog.Input{Text: f.String(), Cursor: f.Cursor, Anchor: f.Anchor}, Hints: hints,
	}, s.dialogArea())
}

// overlayInput hands a key to the skill viewer or the model overlay, whichever is open.
func (s *session) overlayInput(input string) bool {
	if s.viewerOpen() {
		return s.viewerInput(input)
	}

	return s.chooserInput(input)
}

// chooserInput handles a key while the overlay is open and reports it took it; terminal replies and ctrl+c stay with
// PiG.
func (s *session) chooserInput(input string) bool {
	key, ok := keys.Parse(input)
	if !ok {
		return false
	}

	if key.Release {
		return true
	}

	entries := s.entries()

	switch cmd := dialog.Bind(key); cmd { //nolint:exhaustive // the other commands are filter text or nothing
	case dialog.CmdClose:
		s.dismissNative()
		s.choose = chooser{}
	case dialog.CmdSelect:
		s.applyChoice(entries)
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		s.chooserMove(cmd, len(entries))
	default:
		if s.pinKey(key) {
			s.togglePin(entries, s.choose.selected)

			break
		}

		if !s.chooserFilter(key) {
			return key.Char("c")
		}

		s.choose.selected = firstChoice(s.entries())
	}

	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// pinKey reports whether key pins the highlighted model: `p` while the filter is empty, `alt+p` always, since `p` is
// also the first letter of a filter.
func (s *session) pinKey(key keys.Key) bool {
	if s.choose.kind != modelpicker.PickModel {
		return false
	}

	return key.Alt && !key.Ctrl && key.Text == "p" || key.Plain() && key.Text == "p" && s.choose.filter.String() == ""
}

// togglePin pins the model of the row at, or unpins it, in the settings file, and keeps the highlight on it.
func (s *session) togglePin(entries []modelpicker.Entry, at int) {
	if at < 0 || at >= len(entries) || entries[at].Header {
		return
	}

	path := s.live.settingsPath(s.env.Getenv)
	if path == "" {
		s.showLevelToast("No settings file: the agent directory is unknown", fe.ToastError)

		return
	}

	spec := entries[at].Value
	cfg := settings.Load(path)
	cfg.PinnedModels = modelpicker.Toggle(cfg.PinnedModels, spec)

	err := settings.Write(path, cfg)
	if err != nil {
		s.showLevelToast("Cannot save the pin: "+err.Error(), fe.ToastError)

		return
	}

	s.live.cfg.PinnedModels = cfg.PinnedModels

	s.choose.selected = max(0, slices.IndexFunc(s.entries(), func(e modelpicker.Entry) bool { return e.Value == spec }))
}

// chooserFilter edits the filter field with a key and reports whether the field took it.
func (s *session) chooserFilter(key keys.Key) bool {
	f := &s.choose.filter

	switch {
	case key.Char("c") && f.HasSelection():
		s.copySelection(*f)
	case key.Char("x") && f.HasSelection():
		s.copySelection(*f)
		f.DeleteSelection()
	default:
		return f.Press(key)
	}

	return true
}

func firstChoice(entries []modelpicker.Entry) int {
	for i, entry := range entries {
		if !entry.Header {
			return i
		}
	}

	return -1
}

func (s *session) chooserMove(cmd dialog.Command, total int) {
	entries := s.entries()

	at := dialog.StepOver(total, s.choose.selected, cmd, func(i int) bool { return i < len(entries) && entries[i].Header })

	if at >= 0 && at < len(entries) {
		s.choose.selected = at
	}
}

// applyChoice closes the overlay and carries out the picked row: a command runs, a model or level is sent to PiG, which
// takes it only while the editor takes input.
func (s *session) applyChoice(entries []modelpicker.Entry) {
	at := min(s.choose.selected, len(entries)-1)
	if at < 0 || entries[at].Header {
		return
	}

	kind, native := s.choose.kind, s.choose.native
	s.choose = chooser{}

	if native != "" && kind != palettePick {
		s.skipNative, s.hideNative = native, native
		s.act(fe.Action{Node: native, Kind: fe.Choose, Item: entries[at].Value})

		return
	}

	switch kind {
	case palettePick:
		s.runCommand(entries[at].Value)
	case modelpicker.PickThinking:
		s.sendCommand(thinkingCommand + entries[at].Value)
	default:
		s.sendCommand(modelCommand + entries[at].Value)
	}
}

// chooserClick moves the selection to the clicked row, id being its index, and a second click picks it.
func (s *session) chooserClick(id string, count int) bool {
	index, err := strconv.Atoi(id)
	if err != nil {
		return false
	}

	entries := s.entries()
	if index < 0 || index >= len(entries) || entries[index].Header {
		return false
	}

	s.choose.selected = index

	if count > 1 {
		s.applyChoice(s.entries())
	}

	return true
}

// chooserPress pins the model whose star was clicked, and otherwise selects or picks the clicked row.
func (s *session) chooserPress(at mousePoint, count int) bool {
	id := s.hotName(at, kindRow)

	index, err := strconv.Atoi(id)
	if err == nil && s.onStar(at) {
		s.togglePin(s.entries(), index)

		return true
	}

	return s.chooserClick(id, count)
}

// onStar reports whether at lies on the star column of the model overlay's rows.
func (s *session) onStar(at mousePoint) bool {
	if s.choose.kind != modelpicker.PickModel || len(s.mouse.blocks) == 0 {
		return false
	}

	left := s.mouse.blocks[0].X + starFrom

	return at.Col >= left && at.Col < left+dialog.PinCells
}

// closeChooser closes the overlay and reports whether it was open.
func (s *session) closeChooser() bool {
	was := s.choose.open
	s.dismissNative()
	s.choose = chooser{}
	s.clearHover()

	return was
}

// chooserWheelCommand is the move a wheel turn makes: one row per notch.
func chooserWheelCommand(delta int) dialog.Command {
	if delta < 0 {
		return dialog.CmdUp
	}

	return dialog.CmdDown
}

// overlayOpen reports an overlay the frontend owns: the skill viewer or the model overlay.
func (s *session) overlayOpen() bool { return s.viewerOpen() || s.choose.open }

// The titles PiG gives the selectors that /model and /thinking open; a selector has no kind, so its title tells them
// apart.
const (
	nativeModelTitle    = "Select model"
	nativeThinkingTitle = "Thinking Level"
)

// nativeKind is the chooser kind that replaces PiG's selector n, or "" for any other selector.
func nativeKind(n fe.Selector) string {
	switch n.Title {
	case nativeModelTitle:
		return modelpicker.PickModel
	case nativeThinkingTitle:
		return modelpicker.PickThinking
	default:
		return ""
	}
}

// adoptNative swaps PiG's model or thinking selector for our overlay, so a bare /model or /thinking looks and behaves
// like the sidebar click and ctrl+l.
func (s *session) adoptNative() {
	found := false

	for _, e := range s.dock {
		n, ok := e.node.(fe.Selector)
		if !ok || nativeKind(n) == "" {
			continue
		}

		found = true

		if s.skipNative == e.id || s.choose.open || s.viewerOpen() {
			continue
		}

		s.openChooser(nativeKind(n))

		if !s.choose.open {
			s.skipNative = e.id

			continue
		}

		s.choose.native = e.id
	}

	if found {
		return
	}

	s.skipNative, s.hideNative = "", ""

	if s.choose.native != "" {
		s.choose = chooser{}
	}
}

// drawsNative reports that our overlay stands in for the selector with this id, or has just dismissed it.
func (s *session) drawsNative(id string) bool { return s.choose.native == id || s.hideNative == id }

// dismissNative closes PiG's selector behind our overlay, if there is one.
func (s *session) dismissNative() {
	id := s.choose.native
	if id == "" || s.env.Act == nil {
		return
	}

	s.skipNative, s.hideNative = id, id
	s.act(fe.Action{Node: id, Kind: fe.Dismiss})
}

const (
	copiedMessage = "Copied to clipboard"
	copyTimeout   = 3 * time.Second
)

// copyText puts text on the clipboard twice over: OSC 52 through the terminal, and wl-copy or xclip when one is on
// PATH. The helper runs without a shell, off the input loop.
func copyText(out io.Writer, text string) {
	if out != nil {
		// Writes to a [strings.Builder] cannot fail.
		_, _ = io.WriteString(out, "\x1b]52;c;"+base64.StdEncoding.EncodeToString([]byte(text))+"\x07")
	}

	name, args := clipboardHelper()
	if name == "" {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), copyTimeout)
		defer cancel()

		cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // name is a clipboard tool found on PATH
		cmd.Stdin = strings.NewReader(text)
		_ = cmd.Run() // copying is best effort
	}()
}

// clipboardHelper picks the native clipboard tool for the session type; name is "" when there is none.
func clipboardHelper() (name string, args []string) {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		path, err := exec.LookPath("wl-copy")
		if err == nil {
			return path, nil
		}
	}

	if os.Getenv("DISPLAY") != "" {
		path, err := exec.LookPath("xclip")
		if err == nil {
			return path, []string{"-selection", "clipboard"}
		}
	}

	return "", nil
}

// clockInterval is how often the clock repaints; the quota chip shows reset times to the minute, so half a minute keeps
// them at most that late.
const clockInterval = 30 * time.Second

// runClock repaints on a slow beat while something on screen counts time on its own, such as the reset times of the
// quota chip, which would otherwise move only when something else repaints. It ends when the session closes.
func (s *session) runClock(beat <-chan time.Time) {
	for {
		select {
		case <-s.animDone:
			return
		case <-beat:
			s.mu.Lock()

			if s.countsTime() {
				_ = s.paint() // a failed repaint is retried by the next one
			}

			s.mu.Unlock()
		}
	}
}

// countsTime reports whether the screen shows a figure that changes with the clock alone. The caller holds the lock.
func (s *session) countsTime() bool {
	return !s.closed && s.live.cfg.ChipResets() && s.live.view().Quota.Usable()
}

// commandActions carries out the commands of the ctrl+p list that act in the frontend, by command ID.
func commandActions() map[string]func(*session) {
	return map[string]func(*session){
		paletteModel:         func(s *session) { s.openChooser(modelpicker.PickModel) },
		paletteThinking:      func(s *session) { s.openChooser(modelpicker.PickThinking) },
		paletteNextModel:     func(s *session) { s.stepModel(1) },
		palettePreviousModel: func(s *session) { s.stepModel(-1) },
		paletteContext:       (*session).openContext,
		palettePruning:       (*session).openPruning,
		paletteQuota:         (*session).openQuota,
		palettePruned:        (*session).openPruned,
		paletteTodo:          (*session).openTodo,
		paletteSessions:      (*session).openSessions,
		paletteAgents:        (*session).openAgents,
		paletteSettings:      (*session).openSettings,
		paletteKeybinds:      (*session).openKeybinds,
	}
}

// runCommand carries out the command with the id.
func (s *session) runCommand(id string) {
	if act, ok := commandActions()[id]; ok {
		act(s)

		return
	}

	if c, ok := paletteFind(id); ok && c.Send != "" {
		s.sendCommand(c.Send)
	}
}

// stepModel switches to the model step places after the current one.
func (s *session) stepModel(step int) {
	next, ok := s.chooseList().Neighbour(step)
	if !ok {
		s.showLevelToast("No other model to switch to", fe.ToastError)

		return
	}

	s.sendCommand(modelCommand + next.Value)
}

// sendCommand submits a slash command to PiG, or says why it cannot while PiG is not taking input.
func (s *session) sendCommand(text string) {
	if ed, ok := editorNode(s.dock); !ok || !ed.Sendable || s.env.Send == nil {
		s.showLevelToast("Cannot do that now: PiG is not taking input", fe.ToastError)

		return
	}

	s.env.Send(text)
}

// openCommands opens the commands overlay.
func (s *session) openCommands() {
	s.openChooser(palettePick)
	_ = s.paint() // a failed repaint is retried by the next one
}

// palettePick is the kind of the chooser that lists the commands, opened by ctrl+p.
const palettePick = "commands"

// paletteCommand is one line of the commands overlay.
type paletteCommand struct {
	ID, Title string
	Group     string // the section the row sits under while the filter is empty
	Bind      string // the keybinds.Bindings ID whose keys the row shows
	Send      string
}

// IDs of the commands the frontend carries out itself.
const (
	paletteModel         = "model"
	paletteThinking      = "thinking"
	paletteNextModel     = "next-model"
	palettePreviousModel = "previous-model"
	paletteContext       = "context"
	palettePruning       = "pruning"
	paletteQuota         = "quota"
	paletteAgents        = "agents"
	palettePruned        = "pruned"
	paletteTodo          = "todos"
	paletteSessions      = "sessions"
	paletteSettings      = "settings"
	paletteKeybinds      = "keybinds"
)

// The sections of the commands overlay, in the order they show.
const (
	groupModel    = "Model"
	groupContext  = "Context & pruning"
	groupAgents   = "Agents"
	groupSession  = "Session"
	groupSettings = "Settings"
)

// paletteList is the commands overlay, in the order it shows them; each section's rows sit together.
func paletteList() []paletteCommand {
	return []paletteCommand{
		{ID: paletteModel, Title: "Switch Model", Group: groupModel, Bind: keybinds.BindModel},
		{ID: paletteThinking, Title: "Reasoning Effort", Group: groupModel},
		{ID: paletteNextModel, Title: "Next Model", Group: groupModel},
		{ID: palettePreviousModel, Title: "Previous Model", Group: groupModel},
		{ID: paletteContext, Title: "Context", Group: groupContext, Bind: keybinds.BindContext},
		{ID: palettePruning, Title: "Pruning", Group: groupContext},
		{ID: "prune-now", Title: "Prune Now", Group: groupContext, Send: "/prune now"},
		{ID: "prune-on", Title: "Prune On", Group: groupContext, Send: "/prune on"},
		{ID: "prune-off", Title: "Prune Off", Group: groupContext, Send: "/prune off"},
		{ID: palettePruned, Title: "Pruned Results", Group: groupContext, Bind: keybinds.BindPruned},
		{ID: paletteAgents, Title: "Agents", Group: groupAgents, Bind: keybinds.BindAgents},
		{ID: "switch-mode", Title: "Switch Mode", Group: groupAgents, Send: "/agent"},
		{ID: paletteSessions, Title: "Sessions", Group: groupSession, Bind: keybinds.BindSessions},
		{ID: paletteTodo, Title: "To-Do List", Group: groupSession, Bind: keybinds.BindTodo},
		{ID: "cost", Title: "Cost", Group: groupSession, Send: "/cost"},
		{ID: paletteQuota, Title: "Quota", Group: groupSession, Bind: keybinds.BindQuota},
		{ID: "tools", Title: "Tools", Group: groupSession, Send: "/tools"},
		{ID: "prompts", Title: "System Prompt", Group: groupSession, Send: "/prompts"},
		{ID: paletteSettings, Title: "Settings", Group: groupSettings, Bind: keybinds.BindSettings},
		{ID: paletteKeybinds, Title: "Keybinds", Group: groupSettings, Bind: keybinds.BindKeybinds},
	}
}

// detail is what the row shows on the right: the keys of its binding, or else the slash command it sends, so every
// row says how to reach it without the overlay.
func (c paletteCommand) detail() string {
	if bound := keybinds.KeysOf(c.Bind); bound != "" {
		return bound
	}

	return c.Send
}

// available reports whether the slash command c sends is registered, or c sends none.
func (c paletteCommand) available(registered []string) bool {
	if c.Send == "" || registered == nil {
		return true
	}

	name, _, _ := strings.Cut(strings.TrimPrefix(c.Send, "/"), " ")

	return slices.Contains(registered, name)
}

// paletteFind is the command with the id.
func paletteFind(id string) (paletteCommand, bool) {
	for _, c := range paletteList() {
		if c.ID == id {
			return c, true
		}
	}

	return paletteCommand{}, false
}

// paletteEntries are the commands whose title fuzzily matches query (see [dialog.Fuzzy]), best first, as chooser rows
// showing their keys; with no query they keep the order of [paletteList].
func paletteEntries(query string, registered []string) []modelpicker.Entry {
	type scored struct {
		entry modelpicker.Entry
		score int
	}

	list := paletteList()
	found := make([]scored, 0, len(list))

	for _, c := range list {
		if !c.available(registered) {
			continue
		}

		if score, _, ok := dialog.Fuzzy(c.Title, query); ok {
			entry := modelpicker.Entry{Value: c.ID, Title: c.Title, Detail: c.detail(), Info: c.Group}
			found = append(found, scored{entry, score})
		}
	}

	slices.SortStableFunc(found, func(a, b scored) int { return cmp.Compare(b.score, a.score) })

	entries := make([]modelpicker.Entry, len(found))
	for i, f := range found {
		entries[i] = f.entry
	}

	if query != "" {
		return entries
	}

	return paletteSections(entries)
}

// paletteSections puts a section label before each run of commands of one group, as the model overlay does with
// providers; a filtered list is ranked by score, so it shows no sections.
func paletteSections(entries []modelpicker.Entry) []modelpicker.Entry {
	rows := make([]modelpicker.Entry, 0, len(entries)+len(entries)/2) // room for the labels
	group := ""

	for _, entry := range entries {
		if entry.Info != group {
			rows = append(rows, groupGap(rows)...)
			rows = append(rows, modelpicker.Entry{Title: entry.Info, Header: true})
			group = entry.Info
		}

		rows = append(rows, entry)
	}

	return rows
}

// contextData is the breakdown the live file carries, empty before the extension wrote one.
func contextData(live sidebar.Live) ctxwindow.Data {
	if live.Context == nil {
		return ctxwindow.Data{}
	}

	return *live.Context
}

// syncContext gives the overlay the live file's figures and the clock its cache age is counted against.
func (s *session) syncContext() {
	s.ctx.Data, s.ctx.Grid = contextData(s.live.state), s.live.cfg.Grid()
	s.ctx.Prune, s.ctx.Now = s.live.state.Prune, time.Now()
}

// contextTarget names the hot target of the help row's context chip.
const contextTarget = "chip"

// openContext shows the Context overlay.
func (s *session) openContext() {
	s.refreshLive()
	s.syncContext()
	s.ctx.Open()
	s.viewer = viewerContext
	s.clearHover()
	s.mouse.clearSelection()
}

// openPruning shows the Context overlay scrolled to its Pruning section.
func (s *session) openPruning() {
	s.openContext()
	s.ctx.ShowPruning()
}

// contextInput handles a key while the Context overlay is open and reports whether it took it.
func (s *session) contextInput(input string) bool {
	if keybinds.OpensContext(input) {
		s.closeViewer()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	act, taken := s.ctx.Key(input)
	if !taken {
		return false
	}

	switch act { //nolint:exhaustive // ContextNone does nothing
	case ctxwindow.Close:
		hidden := s.hidesReport(s.reportOverlay)
		s.closeViewer()

		if hidden {
			_ = s.paint() // a failed repaint is retried by the next one

			return false
		}
	case ctxwindow.Copy:
		copyText(s.env.Out, s.ctx.Text())
		s.showToast("Copied context to clipboard")
	case ctxwindow.OpenItem:
		s.openContextItem()
	default: // ContextRefresh repaints, and the frame reads the live file again
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// contextClick opens the preview of the clicked category, or on the preview the reading page of the clicked item.
func (s *session) contextClick(at mousePoint) bool {
	index, err := strconv.Atoi(s.hotName(at, kindRow))
	if err != nil || s.ctx.Reading() {
		return false
	}

	if !s.ctx.Previewing() {
		s.ctx.Click(index)

		return true
	}

	if s.ctx.ClickItem(index) {
		s.openContextItem()
	}

	return true
}

// itemReadLimit is the most of an item's file the reading page shows, in bytes; a longer file is cut with a note.
const itemReadLimit = 1 << 20

// openContextItem reads the focused preview item's file and opens its reading page, or says why it cannot.
func (s *session) openContextItem() {
	path, ok := s.ctx.ItemPath()
	if !ok {
		s.showLevelToast("No saved text for this item", fe.ToastWarning)

		return
	}

	text, err := readItem(path)
	if err != nil {
		s.showLevelToast("Cannot read the item: "+err.Error(), fe.ToastError)

		return
	}

	s.ctx.ShowItem(text)
}

// readItem is the text of an item's file, cut at itemReadLimit.
func readItem(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // the path comes from our own extension's report
	if err != nil {
		return "", fmt.Errorf("open %s: %w", filepath.Base(path), err)
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, itemReadLimit+1))
	if err != nil {
		return "", fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}

	if len(data) > itemReadLimit {
		return string(data[:itemReadLimit]) + "\n" + style.Ellipsis + " (cut at 1 MiB)", nil
	}

	return string(data), nil
}

// hotIndex is the number the hovered dialog row names, -1 when none is hovered or it is not a number.
func (s *session) hotIndex() int {
	index, err := strconv.Atoi(s.hot.HoverOf(kindRow))
	if err != nil {
		return -1
	}

	return index
}

func editorNode(dock nodes) (fe.Editor, bool) {
	for _, e := range dock {
		if ed, ok := e.node.(fe.Editor); ok {
			return ed, true
		}
	}

	return fe.Editor{}, false
}

func isWorking(dock nodes) bool {
	return slices.ContainsFunc(dock, func(e entry) bool {
		_, ok := e.node.(fe.Working)

		return ok
	})
}

func (s *session) editorState() editor.State {
	ed, ok := editorNode(s.dock)
	hasText, busy := ok && ed.Text != "", isWorking(s.dock)

	switch {
	case busy && hasText:
		return editor.WorkingDrafting
	case busy:
		return editor.Working
	case hasText:
		return editor.Drafting
	default:
		return editor.Ready
	}
}

// capturingOverlay reports whether an extension overlay takes the keys from the dock.
func (s *session) capturingOverlay() bool {
	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok && !o.NonCapturing {
			return true
		}
	}

	return false
}

// dockView lays the dock's nodes out top to bottom in width cells.
func (s *session) dockView(width int) (rows, popup []string) {
	state := s.editorState()
	capturing := s.capturingOverlay()
	seenEditor := false

	for _, e := range s.dock {
		switch n := e.node.(type) {
		case fe.Editor:
			from, to := s.sel.span(n.Text)
			s.editorRow = len(rows)
			opt := editor.Options{
				From: from, To: to, Blocks: s.live.cfg.ImageChips(), Hover: s.mouse.hoverBlock - 1,
				Starting: !n.Sendable && n.Text == "",
			}
			rows = append(rows, editor.ViewWith(s.palette, n, width, s.pick, state, opt)...)
			seenEditor = true
		case fe.Lines:
			if capturing {
				continue
			}

			if seenEditor {
				popup = append(popup, n.Lines...)
			} else if !variantHides(n.Lines) {
				rows = append(rows, quietRows(n.Lines)...)
			}
		default:
		}
	}

	if mixLayout() {
		rows = s.trimBlankRows(rows)
	}

	return rows, layout.ClipPopup(popup)
}

// quietRows are the dock's rows above the editor without PiG's status after ctrl+o or ctrl+t, "Tool output: expanded",
// in the mixed look: the change itself shows in the chat.
func quietRows(lines []string) []string {
	if !style.Mix || !slices.ContainsFunc(lines, chat.ToggleNoticeRow) {
		return lines
	}

	return slices.DeleteFunc(slices.Clone(lines), chat.ToggleNoticeRow)
}

// dockedAnchor is the anchor of an extension overlay that takes the editor's place, as the ask dialog does, instead of
// floating over the chat. While one shows, the composer is hidden and every key goes to the overlay through PiG.
const dockedAnchor = "bottom-center"

// isDocked reports whether o takes the editor's place, framed at the editor's width, rather than floating.
func isDocked(o fe.Overlay) bool {
	return o.Anchor == dockedAnchor && !o.NonCapturing && !o.Fullscreen
}

// dockedOverlay is the overlay that replaces the editor, if one shows.
func (s *session) dockedOverlay() (fe.Overlay, bool) {
	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok && isDocked(o) {
			return o, true
		}
	}

	return fe.Overlay{}, false
}

// redoState remembers the text an undo took away, so ctrl+shift+z can put it back while nothing else was typed: PiG's
// editor has an undo and no redo.
type redoState struct {
	before  string // the text before the undo
	after   string // the text the undo left
	pending bool   // the undo is not yet seen in a frame
	ready   bool   // after is known
}

// editAction carries out an editing key PiG's editor lacks: word deletes, document start and end, undo and redo.
func (s *session) editAction(input string, ed fe.Editor) bool {
	action, ok := editor.Decode(input)
	if !ok {
		return false
	}

	switch action {
	case editor.Undo:
		s.redo = redoState{before: ed.Text, pending: true}

		if s.env.Undo != nil {
			s.env.Undo()
		}
	case editor.Redo:
		if s.redo.ready && ed.Text == s.redo.after && s.env.Edit != nil {
			s.env.Edit(editor.ReplaceAll(ed.Text, s.redo.before))
			s.redo = redoState{}
		}
	case editor.DeleteWordBack, editor.DeleteWordForward, editor.DocStart, editor.DocEnd:
		s.sendEdit(action, ed)
	default:
	}

	return true
}

// sendEdit makes the edit of an action that changes the text or the cursor; a word delete next to an image block takes
// the whole block.
func (s *session) sendEdit(action editor.Action, ed fe.Editor) {
	if s.env.Edit == nil || s.blockEdit(action, ed) {
		return
	}

	if edit, changes := editor.ActionEdit(action, ed.Text, ed.Cursor); changes {
		s.env.Edit(edit)
	}
}

// blockEdit deletes a word next to an image block as a whole block; it reports whether it did.
func (s *session) blockEdit(action editor.Action, ed fe.Editor) bool {
	if !s.live.cfg.ImageChips() || s.env.Edit == nil || len(editor.Blocks(ed.Text)) == 0 {
		return false
	}

	field := editor.FieldAt(ed.Text, ed.Cursor, ed.Cursor)
	field.Blocks = true

	key := keys.Key{Name: keys.Backspace, Ctrl: true}
	if action == editor.DeleteWordForward {
		key.Name = keys.Delete
	}

	field.Press(key)

	if edit, changed := field.Edit(ed.Text); changed {
		s.env.Edit(edit)
	}

	return true
}

// noteUndo records what an undo left once a frame shows it.
func (s *session) noteUndo() {
	if !s.redo.pending {
		return
	}

	if ed, ok := editorNode(s.dock); ok && ed.Text != s.redo.before {
		s.redo.after, s.redo.pending, s.redo.ready = ed.Text, false, true
	}
}

// legacyEscapeCtrlU is what a legacy terminal sends when Escape is pressed right before ctrl+u: ESC and the control
// byte 0x15 in one sequence, which PiG reads as alt+ctrl+u.
const legacyEscapeCtrlU = "\x1b\x15"

// escapeCtrlU carries out Escape then ctrl+u when a legacy terminal sends both keys in one sequence.
func (s *session) escapeCtrlU(input string, ed fe.Editor) bool {
	if input != legacyEscapeCtrlU {
		return false
	}

	base, field := s.composerField(ed)
	field.Press(keys.Key{Name: keys.Text, Text: "u", Ctrl: true})
	s.applyField(base, field)

	return true
}

// editOrScroll gives a key to the frontend's editing keys, or to the chat's scroll keys: ctrl+home and ctrl+end scroll
// the chat while the editor is empty and move the cursor otherwise.
func (s *session) editOrScroll(input string) bool {
	ed, hasEditor := editorNode(s.dock)

	if hasEditor && s.escapeCtrlU(input, ed) {
		return true
	}

	if key, ok := chat.DecodeKey(input); ok && (key == chat.KeyTop || key == chat.KeyBottom) &&
		(!hasEditor || ed.Text == "") {
		s.chat.Press(key)
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	if hasEditor && s.editAction(input, ed) {
		return true
	}

	if !s.chat.HandleKey(input) {
		return false
	}

	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

func footer(trees ...nodes) (fe.Footer, bool) {
	for _, tree := range trees {
		for _, e := range tree {
			if f, ok := e.node.(fe.Footer); ok {
				return f, true
			}
		}
	}

	return fe.Footer{}, false
}

// Spacing of the row, in cells.
const (
	helpInfoGap      = 2 // blank cells between the hints and the model on the right
	helpMinModelName = 8 // the model name is cut down to this before the thinking level is dropped
)

// helpInfoSep separates the model, its provider and the thinking level.
const helpInfoSep = " " + style.DetailSeparator + " "

// helpQuotaSep separates the windows of the quota chip.
const helpQuotaSep = " " + style.StatusDot + " "

// helpFit shortens the model name, and drops the thinking level once the name would go under helpMinModelName, so that
// "model · thinking" fits width cells.
func helpFit(model, thinking string, width int) (fitted, level string) {
	if model == "" {
		return "", ""
	}

	if thinking != "" && width-ansi.StringWidth(helpInfoSep+thinking) < min(helpMinModelName, ansi.StringWidth(model)) {
		thinking = ""
	}

	room := width
	if thinking != "" {
		room -= ansi.StringWidth(helpInfoSep + thinking)
	}

	return ansi.Truncate(model, max(0, room), style.Ellipsis), thinking
}

// helpModelLabel is the model id without its provider path: "moonshotai/kimi-k2.7-code:floor" shows as
// "kimi-k2.7-code:floor".
func helpModelLabel(id string) string {
	return id[strings.LastIndex(id, "/")+1:]
}

// helpThinkingLabel is the level as the help row shows it: "" for a model that cannot reason, "Thinking Off" when off.
func helpThinkingLabel(level string) string {
	switch level {
	case "":
		return ""
	case thinkingOff:
		return "Thinking Off"
	default:
		return modelpicker.Capitalise(level)
	}
}

// helpQuotaWindows are the texts of the chip's windows, "5h 23%", followed by " ↻2h" when the window says when it
// resets. A zero now leaves the reset times out. It is nil for data with no usable window.
func helpQuotaWindows(q *quota.Data, now time.Time) []string {
	if !q.Usable() {
		return nil
	}

	parts := make([]string, 0, len(q.Windows))

	for _, w := range q.Windows {
		text := fmt.Sprintf("%s %d%%", w.Label, w.Percent())

		if left, ok := w.Left(now); ok && !now.IsZero() {
			text += " " + style.ResetIcon + helpResetIn(left)
		}

		parts = append(parts, text)
	}

	return parts
}

// helpResetIn is the time left in its largest unit, "now" under a minute.
func helpResetIn(left time.Duration) string {
	if short := quota.Short(left); short != "" {
		return short
	}

	return "now"
}

// helpQuotaWindowsBrief is the chip's windows without their reset times, for a narrow help row.
func helpQuotaWindowsBrief(q *quota.Data) []string {
	if !q.Usable() {
		return nil
	}

	parts := make([]string, 0, len(q.Windows))

	for _, w := range q.Windows {
		parts = append(parts, fmt.Sprintf("%s %d%%", w.Label, w.Percent()))
	}

	return parts
}

// helpNearest is the index of the window closest to its limit, the only one the chip colours.
func helpNearest(q *quota.Data) int {
	nearest := 0

	for i := 1; i < len(q.Windows); i++ {
		if q.Windows[i].Used > q.Windows[nearest].Used {
			nearest = i
		}
	}

	return nearest
}

// helpWarnToken is the colour of a window used percent: Error from critical, Warning from warn, the chip's dim colour
// below.
func helpWarnToken(used float64, warn, critical int) style.Token {
	switch {
	case used >= float64(critical):
		return style.Error
	case used >= float64(warn):
		return style.Warning
	default:
		return style.FgMostSubtle
	}
}

// helpContextChip is the context as "ctx 45k/200k", "" while the size or the window is unknown.
func helpContextChip(u fe.ContextUsage) string {
	if u.Unknown || u.ContextWindow <= 0 {
		return ""
	}

	return "ctx " + style.Compact(u.Tokens) + "/" + style.Compact(u.ContextWindow)
}

// helpRow is the row under the editor: hints on the left, the model and thinking level right-aligned and clickable.
//
//nolint:funlen // one row per help entry
func (s *session) helpRow(foot fe.Footer, area layout.Rect) string {
	statuses := foot.ExtensionStatuses
	if !s.live.cfg.ShowStatuses() {
		statuses = nil
	}

	if mixLayout() {
		statuses = mixStatuses(statuses)
	}

	if layoutVariant == variantBox { // the model sits on the box's bottom border
		return s.boxHelpRow(foot, area, statuses)
	}

	model, provider := s.helpModel(foot.Model)
	thinking := helpThinkingLabel(foot.ThinkingLevel)

	if foot.Model == "" || foot.Model == modelUnknown {
		model, thinking = "", ""
	}

	chips := s.helpChips(foot, area.W)

	chipCells := 0
	for _, c := range chips {
		chipCells += ansi.StringWidth(c.text) + ansi.StringWidth(helpInfoSep)
	}

	room := max(0, area.W-helpInfoGap-chipCells)
	if provider != "" && ansi.StringWidth(provider+helpInfoSep+model+helpInfoSep+thinking) <= room {
		model = provider + helpInfoSep + model
	}

	model, thinking = helpFit(model, thinking, room)

	right, modelCells, thinkingFrom := s.infoText(model, thinking)
	rightWidth := ansi.StringWidth(ansi.Strip(right)) + chipCells
	left := editor.HelpRow(s.palette, max(0, area.W-rightWidth-helpInfoGap), statuses, s.editorState())
	pad := max(0, area.W-ansi.StringWidth(left)-rightWidth)
	start := area.X + area.W - rightWidth

	lead := make([]string, 0, len(chips)*chipParts)

	for _, c := range chips {
		cells := ansi.StringWidth(c.text)

		s.hot.Add(hotTarget{ID: c.id, Row: area.Y, From: start, To: start + cells})

		painted := s.hot.Paint(s.palette, c.id, c.token, c.text)
		if c.id == hotID(kindQuota, quotaTarget) {
			painted = s.paintQuotaChip(s.live.view().Quota, c.id, c.parts)
		}

		lead = append(lead, painted, s.palette.Fg(style.Separator, helpInfoSep))

		start += cells + ansi.StringWidth(helpInfoSep)
	}

	right = strings.Join(lead, "") + right

	s.hot.Add(hotTarget{ID: modelpicker.PickModel, Row: area.Y, From: start, To: start + modelCells})

	if thinking != "" {
		end := start + rightWidth - chipCells

		s.hot.Add(hotTarget{ID: modelpicker.PickThinking, Row: area.Y, From: start + thinkingFrom, To: end})
	}

	return left + strings.Repeat(" ", pad) + right
}

// helpModel is the display name of the model id and its provider's name, read from the model list; the bare id when the
// list does not have it.
func (s *session) helpModel(id string) (name, provider string) {
	model := helpModelLabel(id)

	list := s.chooseList()
	for _, m := range list.Available {
		if m.Spec() == id || m.Spec() == list.Current && model == m.ID {
			provider = m.ProviderName
			if provider == "" {
				provider = m.Provider
			}

			return m.Title(), provider
		}
	}

	return model, ""
}

// chipParts is the pieces a chip adds to the row: its text and the separator after it.
const chipParts = 2

// helpChip is one clickable run left of the model in the help row.
type helpChip struct {
	id, text string
	token    style.Token
	parts    []string // quota window texts, painted one by one by threshold
}

// helpChips are the runs the hidden sidebar would have shown: the plan usage, then the context. Both stay visible;
// the quota chip drops reset times first when the row would take more than half its width.
func (s *session) helpChips(foot fe.Footer, width int) []helpChip {
	var chips []helpChip

	if q := s.live.view().Quota; q.Usable() {
		parts := helpQuotaWindows(q, s.chipClock(time.Now()))
		chips = append(chips, helpChip{
			id: hotID(kindQuota, quotaTarget), text: strings.Join(parts, helpQuotaSep),
			token: style.FgMostSubtle, parts: parts,
		})
	}

	chipped := s.compact && layoutVariant == "" || layoutVariant == variantMix
	if text := helpContextChip(foot.ContextUsage); chipped && text != "" {
		chips = append(chips, helpChip{id: hotID(kindContext, contextTarget), text: text, token: style.FgMostSubtle})
	}

	cells := func() (total int) {
		for _, c := range chips {
			total += ansi.StringWidth(c.text + helpInfoSep)
		}

		return total
	}

	if cells() <= width/2 {
		return chips
	}

	for i := range chips {
		if chips[i].id != hotID(kindQuota, quotaTarget) {
			continue
		}

		parts := helpQuotaWindowsBrief(s.live.view().Quota)
		chips[i].parts = parts
		chips[i].text = strings.Join(parts, helpQuotaSep)
	}

	return chips
}

// infoText paints "model · thinking" in the help style, the hovered part in the base colour, and returns the width of
// the model part and where the thinking part starts.
func (s *session) infoText(model, thinking string) (text string, modelCells, thinkingFrom int) {
	paint := func(id, label string) string {
		if s.hot.Hovered(id) {
			return s.palette.Fg(style.FgBase, label)
		}

		return s.palette.Fg(style.FgMostSubtle, label)
	}

	text = paint(modelpicker.PickModel, model)
	modelCells = ansi.StringWidth(model)

	if thinking == "" {
		return text, modelCells, 0
	}

	sep := s.palette.Fg(style.Separator, strings.TrimSpace(helpInfoSep))
	text += " " + sep + " " + paint(modelpicker.PickThinking, thinking)

	return text, modelCells, modelCells + ansi.StringWidth(helpInfoSep)
}

// paintQuotaChip paints the quota chip's windows: every window dim, except the one nearest its limit, which takes the
// warning colour of its threshold when the settings allow it. The whole chip is one hover target.
func (s *session) paintQuotaChip(q *quota.Data, id string, windows []string) string {
	if len(windows) == 0 || q == nil {
		return ""
	}

	nearest := helpNearest(q)
	parts := make([]string, 0, len(windows))

	for i, text := range windows {
		token := style.FgMostSubtle
		if i == nearest && s.live.cfg.ChipColour() {
			token = helpWarnToken(q.Windows[i].Used, s.live.cfg.WarnAt(), s.live.cfg.CriticalAt())
		}

		parts = append(parts, s.hot.Paint(s.palette, id, token, text))
	}

	return strings.Join(parts, s.hot.Paint(s.palette, id, style.FgMostSubtle, helpQuotaSep))
}

// chipClock is the clock the quota chip counts reset times against: zero when the settings turn them off.
func (s *session) chipClock(now time.Time) time.Time {
	if !s.live.cfg.ChipResets() {
		return time.Time{}
	}

	return now
}

// hotTarget is a clickable run of cells [From, To) on one screen row.
type hotTarget struct {
	ID       string
	Row      int
	From, To int
}

// hotMap holds the targets of the last frame and the hovered one; the zero value is ready.
type hotMap struct {
	targets []hotTarget
	masked  int // targets before this index lie under an overlay and cannot be hit
	hover   string
}

// hotID is the id of the target of a kind ("skill", "row", ...) and a name.
func hotID(kind, name string) string { return kind + ":" + name }

// hotSplit is the kind and the name of an id made by hotID; an id without a kind has the whole id as its kind.
func hotSplit(id string) (kind, name string) {
	kind, name, _ = strings.Cut(id, ":")

	return kind, name
}

// Reset forgets the targets of the last frame.
func (m *hotMap) Reset() { m.targets, m.masked = m.targets[:0], 0 }

// Mask hides every target added so far: an overlay drawn next covers them, so a pointer over it hits only what is added
// after.
func (m *hotMap) Mask() { m.masked = len(m.targets) }

// Add registers a clickable run.
func (m *hotMap) Add(t hotTarget) {
	if t.To > t.From {
		m.targets = append(m.targets, t)
	}
}

// At is the id of the target covering a cell, "" for none.
func (m *hotMap) At(row, col int) string {
	for _, t := range m.targets[m.masked:] {
		if t.Row == row && col >= t.From && col < t.To {
			return t.ID
		}
	}

	return ""
}

// SetHover marks the target under the pointer, "" for none, and reports whether that changed.
func (m *hotMap) SetHover(id string) bool {
	changed := m.hover != id
	m.hover = id

	return changed
}

// Prune drops a hover whose target is not in this frame, such as one under an overlay that has closed, and reports
// whether it did.
func (m *hotMap) Prune() bool {
	if m.hover == "" || slices.ContainsFunc(m.targets[m.masked:], func(t hotTarget) bool { return t.ID == m.hover }) {
		return false
	}

	m.hover = ""

	return true
}

// Hover is the id of the target under the pointer, "" for none.
func (m *hotMap) Hover() string { return m.hover }

// HoverOf is the name of the hovered target when it is of kind, "" otherwise.
func (m *hotMap) HoverOf(kind string) string {
	if k, name := hotSplit(m.hover); k == kind {
		return name
	}

	return ""
}

// Hovered reports whether id is the target under the pointer.
func (m *hotMap) Hovered(id string) bool { return id != "" && m.hover == id }

// Paint is text in the colour of token for the target id, shifted toward the foreground while the pointer is over it.
func (m *hotMap) Paint(p style.Palette, id string, token style.Token, text string) string {
	if m.Hovered(id) {
		return p.FgHover(token, text)
	}

	return p.Fg(token, text)
}

// HandleInput takes mouse reports, the chat's scroll keys and a space that expands the focused card; every other key
// stays with PiG's editor and selectors, which report the result in the next frame.
//
//nolint:cyclop // one branch per kind of input
func (s *session) HandleInput(input string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !keys.IsTerminalReply(input) {
		s.chat.FinishStartup()
	}

	if events, ok := mouseParse(input); ok {
		s.handleMouse(events)

		return true
	}

	if s.overlayOpen() {
		return s.overlayInput(input)
	}

	if _, ok := s.dockedOverlay(); ok {
		return false
	}

	if _, _, open := s.pickerNode(); open {
		taken := s.pickerInput(input)
		if taken {
			_ = s.paint() // a failed repaint is retried by the next one
		}

		return taken
	}

	if s.workKey(input) {
		return true
	}

	if s.sidebarKey(input) {
		return true
	}

	if s.focusedCardKey(input) {
		return true
	}

	if s.shortcut(input) {
		return true
	}

	s.typedAt = time.Now()

	ed, hasEditor := editorNode(s.dock)

	if hasEditor && s.composerKey(input, ed) {
		return true
	}

	s.sel = composerSel{}

	return s.editOrScroll(input)
}

// focusedCardKey expands the clicked card on space and clears the card focus on any other key; it reports whether it
// took the key.
func (s *session) focusedCardKey(input string) bool {
	if s.spaceExpands(input) {
		s.chat.Toggle(s.mouse.focusedCard)
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	if input != " " {
		s.mouse.focusedCard = ""
	}

	return false
}

// shortcut carries out a key the frontend owns outside any overlay: the commands overlay on ctrl+p, the keybinds
// overlay on "?" in an empty composer or ctrl+/, the next agent mode on shift+tab, and a newline. It reports whether
// it took the key.
func (s *session) shortcut(input string) bool {
	ed, hasEditor := editorNode(s.dock)

	empty := hasEditor && ed.Text == "" && time.Since(s.typedAt) > typedWindow

	if s.openByKey(input) {
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	if keybinds.CyclesMode(input) && s.live.state.Agents != nil {
		s.sendCommand(nextModeCommand)

		return true
	}

	if keybinds.Backgrounds(input) && s.live.state.Agents.Foreground() {
		s.sendCommand(backgroundCommand)

		return true
	}

	if keybinds.OpensCommands(input) {
		s.openCommands()

		return true
	}

	if keybinds.Opens(input, empty) {
		s.openKeybinds()

		return true
	}

	if !hasEditor || !editor.IsNewline(input) {
		return false
	}

	s.env.Edit(editor.NewlineEdit(ed.Text, ed.Cursor))
	s.sel = composerSel{}

	return true
}

// openByKey opens the overlay whose own key input is, and reports whether there was one.
func (s *session) openByKey(input string) bool {
	switch {
	case keybinds.OpensContext(input):
		s.openContext()
	case keybinds.OpensQuota(input):
		s.openQuota()
	case keybinds.OpensAgents(input):
		s.openAgents()
	case keybinds.OpensPruned(input):
		s.openPruned()
	case keybinds.OpensTodo(input):
		s.openTodo()
	case keybinds.OpensSessions(input):
		s.openSessions()
	case keybinds.OpensModel(input):
		s.openChooser(modelpicker.PickModel)
	case keybinds.OpensSettings(input):
		s.openSettings()
	default:
		return false
	}

	return true
}

const (
	sessionsID        = "truffle/sessions"
	sessionsRenameID  = sessionsID + "/rename"
	sessionsConfirmID = sessionsID + "/delete"
	sessionsTitle     = "Sessions"
	newSessionTitle   = "New session"
	renameTitle       = "Rename session"
	deleteTitle       = "Delete session"
)

// sessionList is the own session list: the filter, the highlighted entry, the rows read from disk and their clock.
type sessionList struct {
	filter   editor.Field
	selected int
	rows     []sessions.Row
	now      time.Time
	reader   sessions.Reader
	rename   *sessionRename  // open rename input, nil while the list itself shows
	confirm  *sessionConfirm // open delete confirmation, nil while the list itself shows
}

// sessionRename is the open rename input: the session's id ("" for the current empty row) and the name typed so far.
type sessionRename struct {
	id    string
	field editor.Field
}

// sessionConfirm is the open delete confirmation: the session's id and the title it names in the dialog.
type sessionConfirm struct {
	id    string
	title string
}

// sessionEntry is one row of the session list: the New session action or a session from disk.
type sessionEntry struct {
	title      string
	age        string
	id         string
	current    bool
	newSession bool
	match      []int
}

// openSessions shows the workspace's session list, read from the session files on every open.
func (s *session) openSessions() {
	now := time.Now()
	foot := s.currentFooter()
	path := s.live.sessionFile
	dir := ""

	if path != "" {
		dir = filepath.Dir(path)
	}

	s.sessions.now = now
	s.sessions.filter = editor.NewField("")
	s.sessions.rows = s.sessions.reader.List(dir, path, foot.SessionName, now)
	s.sessions.selected = 0
	s.sessions.rename = nil
	s.sessions.confirm = nil

	for i, e := range s.sessionEntries() {
		if e.current {
			s.sessions.selected = i

			break
		}
	}

	s.viewer = viewerSessions
	s.clearHover()
	s.mouse.clearSelection()
}

// sessionEntries are the New session row and the sessions that fuzzily match the filter, best match first while
// filtering and newest first otherwise.
func (s *session) sessionEntries() []sessionEntry {
	query := s.sessions.filter.String()

	type scored struct {
		entry sessionEntry
		score int
	}

	entries := make([]scored, 0, len(s.sessions.rows)+1)

	add := func(e sessionEntry) {
		score, match, ok := dialog.Fuzzy(e.title, query)
		if !ok {
			return
		}

		e.match = match
		entries = append(entries, scored{entry: e, score: score})
	}

	add(sessionEntry{title: newSessionTitle, newSession: true})

	for _, row := range s.sessions.rows {
		add(sessionEntry{
			title: row.Title, age: sessions.Age(s.sessions.now, row.Modified), id: row.ID, current: row.Current,
		})
	}

	if query != "" {
		slices.SortStableFunc(entries, func(a, b scored) int { return cmp.Compare(b.score, a.score) })
	}

	out := make([]sessionEntry, len(entries))
	for i, e := range entries {
		out[i] = e.entry
	}

	return out
}

// sessionListBlock draws the open session list, or its rename input or delete confirmation while that is open.
func (s *session) sessionListBlock() dialog.Block {
	if r := s.sessions.rename; r != nil {
		return s.modal.Prompt(s.palette, sessionsRenameID, dialog.Prompt{
			Title: renameTitle,
			Input: dialog.Input{Text: r.field.String(), Cursor: r.field.Cursor, Anchor: r.field.Anchor},
			Hints: []dialog.Hint{{Key: keyEnter, Desc: "rename"}, {Key: keyEsc, Desc: keyCancel}},
		}, s.dialogArea())
	}

	if c := s.sessions.confirm; c != nil {
		return s.modal.Confirm(s.palette, sessionsConfirmID, dialog.Confirm{
			Title: deleteTitle, Text: "Delete " + strconv.Quote(c.title) + "? This cannot be undone.",
			Hints: []dialog.Hint{{Key: "y", Desc: "delete"}, {Key: "n", Desc: keyCancel}},
		}, s.dialogArea())
	}

	entries := s.sessionEntries()
	rows := make([]dialog.Row, len(entries))

	for i, e := range entries {
		rows[i] = dialog.Row{Title: e.title, Info: e.age, Current: e.current, Match: e.match}
	}

	f := s.sessions.filter
	hints := []dialog.Hint{
		{Key: keyEnter, Desc: "choose"}, {Key: "r", Desc: "rename"}, {Key: "d", Desc: "delete"}, dialog.HintClose,
	}

	return s.modal.Choose(s.palette, sessionsID, dialog.Choice{
		Title: sessionsTitle, Rows: rows, Selected: min(s.sessions.selected, len(rows)-1),
		Filter: dialog.Input{Text: f.String(), Cursor: f.Cursor, Anchor: f.Anchor}, Hints: hints,
	}, s.dialogArea())
}

// sessionsViewer is the viewer registry entry of the session list.
func (s *session) sessionsViewer() viewer {
	return viewer{
		Keys: s.sessionsInput, Scroll: sessionListScroll{s}, Click: s.sessionsClick,
		Render: func() dialog.Block { return s.sessionListBlock() },
	}
}

// sessionsInput handles a key while the session list is open and reports whether it took it.
func (s *session) sessionsInput(input string) bool {
	if keybinds.OpensSessions(input) {
		s.closeViewerAndOverlay()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	key, ok := keys.Parse(input)
	if !ok {
		return false
	}

	if key.Release {
		return true
	}

	if s.sessionModalKey(key) {
		s.mouse.clearSelection()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	entries := s.sessionEntries()
	if s.sessionActionKey(key, entries) {
		s.mouse.clearSelection()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	switch cmd := dialog.Bind(key); cmd { //nolint:exhaustive // the other commands are filter text or nothing
	case dialog.CmdClose:
		hidden := s.hidesReport(s.reportOverlay)
		s.closeViewer()
		s.mouse.clearSelection()
		_ = s.paint() // a failed repaint is retried by the next one

		return !hidden
	case dialog.CmdSelect:
		s.applySessionPick(entries)
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		s.sessionsMove(cmd, len(entries))
	default:
		before := s.sessions.filter.String()
		if !s.sessionsFilter(key) {
			return false
		}

		if s.sessions.filter.String() != before {
			s.sessions.selected = 0
		}
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// sessionModalKey routes a key to the open rename input or delete confirmation and reports whether one was open.
func (s *session) sessionModalKey(key keys.Key) bool {
	switch {
	case s.sessions.rename != nil:
		s.sessionRenameKey(key)

		return true
	case s.sessions.confirm != nil:
		s.sessionDeleteKey(key)

		return true
	default:
		return false
	}
}

// sessionActionKey runs r rename or d delete on the highlighted session row and reports whether key was one.
func (s *session) sessionActionKey(key keys.Key, entries []sessionEntry) bool {
	at := min(s.sessions.selected, len(entries)-1)
	if at < 0 || key.Name != keys.Text || key.Ctrl || entries[at].newSession {
		return false
	}

	alt := key.Alt
	plain := key.Plain() && s.sessions.filter.String() == ""

	if !alt && !plain {
		return false
	}

	switch key.Text {
	case "r":
		s.sessions.rename = &sessionRename{id: entries[at].id, field: editor.NewField("")}

		return true
	case "d":
		if entries[at].current {
			s.showLevelToast("Cannot delete the current session", fe.ToastError)

			return true
		}

		s.sessions.confirm = &sessionConfirm{id: entries[at].id, title: entries[at].title}

		return true
	default:
		return false
	}
}

// sessionRenameKey edits the open rename input: enter submits it, esc returns to the list.
func (s *session) sessionRenameKey(key keys.Key) {
	r := s.sessions.rename
	if r == nil {
		return
	}

	switch {
	case key.Name == keys.Escape:
		s.sessions.rename = nil
	case key.Name == keys.Enter:
		s.submitSessionRename()
	case key.Char("c") && r.field.HasSelection():
		s.copySelection(r.field)
	case key.Char("x") && r.field.HasSelection():
		s.copySelection(r.field)
		r.field.DeleteSelection()
	default:
		r.field.Press(key)
	}
}

// sessionDeleteKey handles the open delete confirmation: y deletes, esc returns to the list.
func (s *session) sessionDeleteKey(key keys.Key) {
	c := s.sessions.confirm
	if c == nil {
		return
	}

	if key.Name == keys.Escape || key.Plain() && key.Text == "n" {
		s.sessions.confirm = nil

		return
	}

	if key.Plain() && key.Text == "y" {
		s.sessions.confirm = nil
		s.closeViewerAndOverlay()
		s.mouse.clearSelection()
		s.sendCommand("/sessions delete " + c.id)
	}
}

// submitSessionRename closes the list and renames the picked session when the name is not empty.
func (s *session) submitSessionRename() {
	r := s.sessions.rename
	if r == nil {
		return
	}

	name := strings.TrimSpace(r.field.String())
	if name == "" {
		return
	}

	s.sessions.rename = nil
	s.closeViewerAndOverlay()
	s.mouse.clearSelection()
	s.sendCommand("/sessions rename " + r.id + " " + name)
}

// sessionsFilter edits the filter field with a key and reports whether the field took it.
func (s *session) sessionsFilter(key keys.Key) bool {
	return s.sessions.filter.Press(key)
}

// sessionsMove moves the highlight over total entries.
func (s *session) sessionsMove(cmd dialog.Command, total int) {
	if at := dialog.Step(total, s.sessions.selected, cmd); at >= 0 {
		s.sessions.selected = at
	}
}

// applySessionPick closes the list and carries out the picked row: a new session, or a switch by the session's id.
func (s *session) applySessionPick(entries []sessionEntry) {
	at := min(s.sessions.selected, len(entries)-1)
	if at < 0 {
		return
	}

	pick := entries[at]

	s.closeViewerAndOverlay()
	s.mouse.clearSelection()

	if pick.newSession {
		s.sendCommand("/new")

		return
	}

	if pick.id == "" {
		return
	}

	s.sendCommand("/sessions switch " + pick.id)
}

// sessionsClick picks the clicked row.
func (s *session) sessionsClick(at mousePoint) bool {
	index, err := strconv.Atoi(s.hotName(at, kindRow))
	if err != nil {
		return false
	}

	entries := s.sessionEntries()
	if index < 0 || index >= len(entries) {
		return false
	}

	s.sessions.selected = index
	s.applySessionPick(entries)

	return true
}

// sessionListScroll moves the list's highlight for the mouse wheel and a visual viewer's scrolling keys.
type sessionListScroll struct{ s *session }

// Scroll moves the highlight by delta rows.
func (r sessionListScroll) Scroll(delta int) {
	cmd := dialog.CmdDown
	if delta < 0 {
		cmd, delta = dialog.CmdUp, -delta
	}

	for range max(delta, 0) {
		r.s.sessionsMove(cmd, len(r.s.sessionEntries()))
	}
}

// Page moves the highlight by pages pages.
func (r sessionListScroll) Page(pages int) {
	cmd := dialog.CmdPageDown
	if pages < 0 {
		cmd, pages = dialog.CmdPageUp, -pages
	}

	for range max(pages, 0) {
		r.s.sessionsMove(cmd, len(r.s.sessionEntries()))
	}
}

// Top moves the highlight to the first row.
func (r sessionListScroll) Top() { r.s.sessionsMove(dialog.CmdTop, len(r.s.sessionEntries())) }

// Bottom moves the highlight to the last row.
func (r sessionListScroll) Bottom() { r.s.sessionsMove(dialog.CmdBottom, len(r.s.sessionEntries())) }

const (
	livePoll = 500 * time.Millisecond

	// liveBurstPoll, liveBurstFor and liveSettle cover the gap between the frame that changes the session file and the
	// extension finishing its live file, so a switch and /new show their sidebar before the next regular poll.
	liveBurstPoll = 10 * time.Millisecond
	liveBurstFor  = time.Second
	liveSettle    = 200 * time.Millisecond
)

// liveState follows the live file truffle-core writes for the session.
type liveState struct {
	sessionFile string
	reader      sidebar.Reader
	state       sidebar.Live

	cfgReader settings.Reader
	cfg       settings.Settings

	pages settings.PageReader // the files behind the settings pages extensions add

	themeIndex themeIndex
}

// view is the live state as the settings let the sidebar and header show it.
func (l *liveState) view() sidebar.Live {
	live := l.state
	if !l.cfg.ShowGit() {
		live.Git = nil
	}

	if !l.cfg.ShowLiveUsage() {
		live.Streaming = nil
	}

	return live
}

// agentDir is PiG's agent directory, "" when unknown.
func agentDir(getenv func(string) string) string {
	dir, err := sdk.AgentDir()
	if err != nil {
		return getenv("PIG_CODING_AGENT_DIR")
	}

	return dir
}

// settingsPath is the settings file under the agent directory; "" when the directory is unknown.
func (l *liveState) settingsPath(getenv func(string) string) string {
	return settings.Path(agentDir(getenv))
}

// themeEntries are the themes truffle-core's base24 package described, by id.
func (l *liveState) themeEntries(getenv func(string) string) map[string]themeEntry {
	return l.themeIndex.Read(themePath(agentDir(getenv)))
}

// refreshSettings rereads the settings file when it changed and reports whether it did.
func (l *liveState) refreshSettings(getenv func(string) string) bool {
	cfg, changed := l.cfgReader.Read(l.settingsPath(getenv))
	l.cfg = cfg

	return changed
}

// refreshLive rereads the live file now so a viewer opened from a typed command sees the figures it just published.
func (s *session) refreshLive() {
	if s.env.Getenv != nil {
		s.live.refresh(s.env.Getenv)
	}
}

// applySettings pushes the chat's limits from the settings; it reports whether the screen may differ.
func (s *session) applySettings() bool {
	changed := s.live.refreshSettings(s.env.Getenv)
	s.chat.SetLimits(s.live.cfg.ToolRows(), s.live.cfg.ThinkingRows())
	s.chat.SetLook(chat.Look{ImageBlocks: s.live.cfg.ImageChips(), Full: s.live.cfg.Blocks() == settings.BlocksFull})

	return changed
}

// refresh rereads the file when it changed and reports whether it did.
func (l *liveState) refresh(getenv func(string) string) bool {
	path := os.Getenv(sidebar.OverrideEnv)

	if path == "" {
		dir, err := sdk.AgentDir()
		if err != nil {
			dir = getenv("PIG_CODING_AGENT_DIR")
		}

		path = sidebar.Path(dir, l.sessionFile)
	}

	state, changed := l.reader.Read(path)
	l.state = state

	return changed
}

// wakeLive tells the watcher to poll fast until the new session's live file arrives.
func (s *session) wakeLive() {
	select {
	case s.liveWake <- struct{}{}:
	default:
	}
}

// watchLive polls the live file and repaints when it changed or the sidebar's scrollbar needs to hide.
func (s *session) watchLive() func() {
	done := make(chan struct{})

	go s.serveLive(done)

	return func() { close(done) }
}

// serveLive runs the live file timer until done, polling fast around a session change and on the regular beat
// otherwise.
func (s *session) serveLive(done <-chan struct{}) {
	timer := time.NewTimer(livePoll)
	defer timer.Stop()

	var fastUntil time.Time

	for {
		select {
		case <-done:
			return
		case <-s.liveWake:
			fastUntil = time.Now().Add(liveBurstFor)

			resetTimer(timer, liveBurstPoll)
		case now := <-timer.C:
			if s.pollLive(now) && now.Before(fastUntil) {
				fastUntil = now.Add(liveSettle)
			}

			resetTimer(timer, liveWait(fastUntil, now))
		}
	}
}

// pollLive refreshes the live file, settings and animation and repaints when they changed; it reports whether the live
// file changed.
func (s *session) pollLive(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	refreshed := s.live.refresh(s.env.Getenv)
	changed := s.applySettings()
	s.syncAnimation()

	if changed || refreshed || s.bar.Animating(now) || s.pruneAging() {
		_ = s.paint() // a failed repaint is retried by the next one
	}

	return refreshed
}

// liveWait is how long the watcher waits after now: the fast interval during a burst, the regular poll otherwise.
func liveWait(fastUntil, now time.Time) time.Duration {
	if now.Before(fastUntil) {
		return liveBurstPoll
	}

	return livePoll
}

// resetTimer re-arms timer for d, draining a pending tick first.
func resetTimer(timer *time.Timer, d time.Duration) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}

	timer.Reset(d)
}

// pruneAging reports whether the open Context overlay shows a cache age that moves with the clock.
func (s *session) pruneAging() bool {
	d := s.live.state.Prune

	return s.viewer == viewerContext && d != nil && d.Shown() && d.Cache.LastResponseAt > 0
}

// sidebarRows draws the sidebar pane from the footer and the live file.
func (s *session) sidebarRows(area layout.Rect, foot fe.Footer) []string {
	return s.bar.Render(s.palette, sidebar.Input{
		Footer: foot, Live: s.live.view(), Version: s.env.Version, Now: time.Now(),
		HoverSkill: s.hot.HoverOf(kindSkill), HoverSection: s.hot.HoverOf(kindSection),
		HoverAgents: s.hot.HoverOf(kindAgents) != "",
		Dim:         s.live.cfg.Contrast() == settings.ContrastDim,
		Card:        s.live.cfg.Usage() == settings.UsageCard, Focused: s.sidebarFocused,
	}, area.W, area.H)
}

// dialogArea is the column dialogs draw in: the chat pane's left cell and width, on the terminal's rows.
func (s *session) dialogArea() dialog.Area {
	chatArea := s.geometry(0).Chat

	return dialog.Area{X: chatArea.X, W: chatArea.W, Rows: s.rows}
}

// putModals draws the dialog of the dock's selector or settings, then the overlays, over everything else; each row
// replaces whatever lies under it. A fullscreen overlay covers the whole screen.
func (s *session) putModals(grid [][]segment) {
	var blocks []dialog.Block

	s.modal.Hover = s.hot.HoverOf(kindRow)
	s.modal.TabHover = s.hot.HoverOf(kindTab)

	if s.putViewer(grid) {
		return
	}

	if s.choose.open {
		blocks = append(blocks, s.chooserBlock())
	}

	for _, e := range s.dock {
		switch n := e.node.(type) {
		case fe.Selector:
			if s.drawsNative(e.id) || waitsInBox() && dialog.IsPermission(n) { // the box draws a permission in its place
				continue
			}

			s.syncFilter(e.id+"/selector", n.Query)
			s.settle(e.id, n)
			s.modal.Query = s.filterInput()
			blocks = append(blocks, s.modal.Selector(s.palette, e.id, s.themePicker(n), s.dialogArea()))
		case fe.Settings:
			blocks = append(blocks, s.settingsBlock(e.id, n))
		default:
		}
	}

	if s.localSettings && !slices.ContainsFunc(s.dock, isPickerEntry) {
		blocks = append(blocks, s.settingsBlock(localSettingsID, s.localSettingsNode()))
	}

	blocks = append(blocks, s.overlayBlocks()...)

	s.putBlocks(grid, blocks)
}

// overlayBlocks are the extensions' overlays, minus the report screen that one of our overlays stands in for.
func (s *session) overlayBlocks() []dialog.Block {
	var blocks []dialog.Block

	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok && !s.hidesReport(e.id) {
			block := dialog.Overlay(s.palette, o, s.dialogArea())
			if isDocked(o) {
				o = s.boxDocked(o)
				gap := boxDockGap()
				block = s.boxDockLines(o, s.dockArea.W)
				block.X, block.Y = s.dockArea.X, s.dockArea.Y+gap
				block.Lines = block.Lines[:min(len(block.Lines), max(0, s.dockArea.H-gap))]
				block.Docked = true
			}

			block.Node = e.id
			blocks = append(blocks, block)
		}
	}

	if w, ok := s.waiting(s.dockArea.W - waitingFrame); ok {
		gap := boxDockGap()
		block := s.waitingBlock(w, s.dockArea.W)
		block.X, block.Y = s.dockArea.X, s.dockArea.Y+gap
		block.Lines = block.Lines[:min(len(block.Lines), max(0, s.dockArea.H-gap))]
		blocks = append(blocks, block)
	}

	return blocks
}

// dimBackground paints the chat, sidebar and dock behind a modal overlay in TextSubtle so they do not compete with it.
// In the mix look the backgrounds stay, so the transcript keeps its panels and only its text steps back.
func (s *session) dimBackground(grid [][]segment) {
	for r := range grid {
		for i := range grid[r] {
			text := ansi.Strip(grid[r][i].text)
			if style.Mix {
				text = style.KeepBackgrounds(grid[r][i].text)
			}

			grid[r][i].text = s.palette.Fg(style.TextSubtle, text)
		}
	}
}

// putBlocks registers blocks as panes and draws them over the grid.
func (s *session) putBlocks(grid [][]segment, blocks []dialog.Block) {
	s.mouse.blocks = blocks

	if len(blocks) > 0 {
		s.hot.Mask()

		if !mixLayout() || slices.ContainsFunc(blocks, func(b dialog.Block) bool { return !b.Docked }) {
			s.dimBackground(grid) // the mixed look leaves the chat as it is under a dialog in the editor's place
		}
	}

	for n := range blocks {
		block := blocks[n]
		pane := blockPane(n, block, s.columns)
		block.Lines = s.register(pane)
		s.hotBlock(block, pane.area)

		for i, line := range block.Lines {
			row := block.Y + i
			if row >= len(grid) {
				break
			}

			grid[row] = cover(grid[row], block.X, line, s.columns)
		}
	}
}

// hotBlock registers the clickable rows and tabs of a dialog drawn in area.
func (s *session) hotBlock(block dialog.Block, area layout.Rect) {
	if block.List != nil {
		for i, id := range block.List.Rows {
			s.hot.Add(hotTarget{
				ID: hotID(kindRow, id), Row: block.Y + block.List.Top + i, From: area.X, To: area.X + area.W,
			})
		}
	}

	for i, span := range block.Tabs {
		if span[0] == span[1] {
			continue
		}

		s.hot.Add(hotTarget{
			ID: hotID(kindTab, strconv.Itoa(i)), Row: block.Y + block.TabRow, From: block.X + span[0], To: block.X + span[1],
		})
	}
}

// cover puts text at column over the segments of a row: what the text hides is cut away, what sticks out stays.
func cover(segments []segment, column int, text string, columns int) []segment {
	const pieces = 3 // a segment cut in two, and the text

	width := ansi.StringWidth(text)
	out := make([]segment, 0, len(segments)+pieces)

	for _, seg := range segments {
		segWidth := ansi.StringWidth(seg.text)
		end := seg.column + segWidth

		if end <= column || seg.column >= column+width {
			out = append(out, seg)

			continue
		}

		if seg.column < column {
			out = append(out, segment{column: seg.column, text: ansi.Cut(seg.text, 0, column-seg.column) + style.Reset})
		}

		if end > column+width {
			out = append(out, segment{column: column + width, text: ansi.Cut(seg.text, column+width-seg.column, segWidth)})
		}
	}

	return append(out, segment{column: column, text: ansi.Truncate(text, max(0, columns-column), "") + style.Reset})
}

const (
	enableMouse  = "\x1b[?1000h\x1b[?1003h\x1b[?1006h"
	disableMouse = "\x1b[?1006l\x1b[?1003l\x1b[?1000l"

	wheelWindow = 16 * time.Millisecond // wheel turns closer than this move the view once
	wheelLines  = 3                     // rows one notch scrolls in the chat and the sidebar
	doubleClick = 2
)

// press is a left button held down inside a pane's selectable area.
type press struct {
	pane   paneID
	anchor mousePoint
	top    int // the chat's first list row at the press, the frame anchor is in
}

// mouseState is everything the pointer touches; the session's lock guards it.
type mouseState struct {
	panes  []pane         // of the last frame
	blocks []dialog.Block // the dialogs of the last frame
	sel    selection

	held        *press
	copyOnLift  bool // a drag or multi-click marked text that the release copies
	clicks      mouseClicks
	wheel       mouseCoalescer
	wheelAt     mousePoint
	toast       string
	toastLevel  fe.ToastLevel
	seenToasts  map[string]bool // transcript toasts already shown
	toastSeq    int
	toastTimer  *time.Timer // the clock of the toast showing
	focusedCard string      // the card last clicked: space toggles it while the editor is empty
	hoverBlock  int         // 1 + the UTF-16 start of the hovered image block; 0 for none
}

func (m *mouseState) clearSelection() bool {
	was := m.sel.active
	m.sel, m.held, m.copyOnLift = selection{}, nil, false

	return was
}

// handleMouse takes every report in input; none of them ever reaches PiG's editor.
func (s *session) handleMouse(events []mouseEvent) {
	changed := false

	for _, event := range events {
		if s.mouseEvent(event) {
			changed = true
		}
	}

	if changed {
		_ = s.paint() // a failed repaint is retried by the next one
	}
}

func (s *session) mouseEvent(event mouseEvent) bool {
	at := mousePoint{Row: event.Y, Col: event.X}

	switch {
	case event.Kind == mouseMove:
		return s.hover(at)
	case event.Kind == mouseWheel:
		s.wheelTurn(event.Delta, at)

		return false
	case event.Button != mouseLeft:
		return false
	case event.Kind == mousePress:
		return s.press(at)
	case event.Kind == mouseDrag:
		return s.drag(at)
	case event.Kind == mouseRelease:
		return s.release()
	default:
		return false
	}
}

// The kinds of hot target the frontend registers; see hotID.
const (
	kindCard    = "card"    // a chat entry
	kindSkill   = "skill"   // a sidebar skill row
	kindSection = "section" // a sidebar section header
	kindRow     = "row"     // a dialog row
	kindTab     = "tab"     // a dialog tab label
	kindQuota   = "quota"   // the sidebar's plan usage rows, or the help row's quota chip
	kindContext = "context" // the help row's context chip

	kindAgents = "agents" // the sidebar's agents rows
)

// hotName is the name of the target under a cell when it is of the kind, "" otherwise.
func (s *session) hotName(at mousePoint, kind string) string {
	if got, name := hotSplit(s.hot.At(at.Row, at.Col)); got == kind {
		return name
	}

	return ""
}

// hover moves the pointer over what lies under at; every hovered thing is a hot target, drawn lit on the next frame.
func (s *session) hover(at mousePoint) bool {
	blockChanged := s.hoverBlockAt(at)

	return s.hot.SetHover(s.hot.At(at.Row, at.Col)) || blockChanged
}

// clearHover forgets what the pointer was over, for when the screen under it changed.
func (s *session) clearHover() {
	s.hot.SetHover("")
	s.mouse.hoverBlock = 0
}

// opener is what a click on the hot target opens: the Quota, Agents or Context overlay; nil for any other target.
func (s *session) opener(id string) func() {
	switch id {
	case hotID(kindQuota, quotaTarget):
		return s.openQuota
	case hotID(kindAgents, agentsTarget):
		return s.openAgents
	case hotID(kindContext, contextTarget):
		return s.openContext
	default:
		if kind, name := hotSplit(id); kind == kindWork {
			return func() { s.workClick(name) }
		}

		return nil
	}
}

// hotClick acts on a click on a clickable run of the help row or the sidebar: the model or the thinking level opens its
// overlay, and the chips and rows open theirs (see opener).
func (s *session) hotClick(at mousePoint) bool {
	id := s.hot.At(at.Row, at.Col)

	if open := s.opener(id); open != nil && !s.viewerOpen() && !s.choose.open {
		s.sidebarFocused = false

		open()

		return true
	}

	if (id != modelpicker.PickModel && id != modelpicker.PickThinking) || s.viewerOpen() || s.choose.open {
		return false
	}

	s.openChooser(id)

	return true
}

func (s *session) press(at mousePoint) bool {
	changed := s.mouse.clearSelection()
	count := s.mouse.clicks.Press(time.Now(), at.Col, at.Row)

	if s.hotClick(at) {
		return true
	}

	p, ok := s.paneAt(at)
	if !ok {
		if s.closeViewerAndOverlay() {
			return true
		}

		return s.closeChooser() || changed
	}

	s.blurSidebarOutside(p)

	// A header only toggles its section: no drag, and no word or line selection on a double or triple click.
	if s.onHeader(p, at) {
		return s.click(p, at, count) || changed
	}

	changed = s.click(p, at, count) || changed
	if s.viewerOpen() {
		return true
	}

	// The extension's component owns a click on its overlay: no text selection over it.
	if _, forwarded := s.overlayCell(p, at); forwarded || !mouseInside(p.text, at) {
		return changed
	}

	return s.startSelection(p, at, count) || changed
}

// startSelection begins a drag on a single click, and selects a word on a double click or a line on a triple one.
func (s *session) startSelection(p pane, at mousePoint, count int) bool {
	switch count {
	case 1:
		s.mouse.held = &press{pane: p.id, anchor: at, top: s.chat.Top()}

		return false
	case doubleClick:
		return s.selectRun(p, at, mouseWordAt)
	default:
		return s.selectRun(p, at, lineAround)
	}
}

// lineAround is mouseLineAt for a pointer anywhere on the row.
func lineAround(line string, _ int) (from, to int, ok bool) {
	return mouseLineAt(line)
}

// click acts on the clickable thing under a press: a card toggles, a dialog row highlights and, clicked twice, chooses.
func (s *session) click(p pane, at mousePoint, count int) bool {
	if handled, changed := s.ownClick(p, at, count); handled {
		return changed
	}

	if s.pickerClick(p, at, count) {
		return true
	}

	if p.id.kind == paneSidebar {
		return s.sidebarClick(at, count)
	}

	if s.overlayClick(p, at, count) {
		return false
	}

	if p.id.kind == paneChat {
		if id := s.hotName(at, kindCard); id != "" {
			return s.clickCard(id, count)
		}

		return false
	}

	id := s.hotName(at, kindRow)
	if id == "" || p.id.kind != paneModal || s.env.Act == nil {
		return false
	}

	kind := fe.Highlight
	if count > 1 {
		kind = fe.Choose
	}

	s.act(fe.Action{Node: s.mouse.blocks[p.id.index].List.Node, Kind: kind, Item: id})

	return false
}

// sidebarClick acts on a click in the sidebar: a section header folds and a skill opens its viewer.
func (s *session) sidebarClick(at mousePoint, count int) bool {
	kind, name := hotSplit(s.hot.At(at.Row, at.Col))

	switch kind {
	case kindSection:
		if count != 1 {
			return false
		}

		if name == sidebar.TitleContext {
			s.sidebarFocused = false
			s.openContext()

			return true
		}

		s.bar.Toggle(name)

		return true
	case kindSkill:
		skill, ok := s.bar.SkillNamed(name)
		if !ok {
			return false
		}

		s.sidebarFocused = false
		s.openSkill(skill)

		return true
	default:
		return false
	}
}

// selectRun marks the run find picks on the row under at (a word, or the line), which the release copies.
func (s *session) selectRun(p pane, at mousePoint, find func(line string, column int) (from, to int, ok bool)) bool {
	row := at.Row - p.area.Y
	if row < 0 || row >= len(p.raw) {
		return false
	}

	from, to, ok := find(p.raw[row], at.Col-p.area.X)

	from, to = max(from+p.area.X, p.text.X), min(to+p.area.X, p.text.X+p.text.W)
	if !ok || from >= to {
		return false
	}

	s.mouse.sel = selection{
		active: true, pane: p.id, top: s.chat.Top(),
		anchor: mousePoint{Row: at.Row, Col: from}, cursor: mousePoint{Row: at.Row, Col: to - 1},
	}
	s.mouse.copyOnLift = true

	return true
}

func (s *session) drag(at mousePoint) bool {
	held := s.mouse.held
	if held == nil {
		return false
	}

	p, ok := s.paneByID(held.pane)
	if !ok {
		return false
	}

	s.mouse.clicks.Reset()

	if p.id.kind == paneChat {
		s.chat.Scroll(edgeScroll(p.text, at))
		s.chat.Render(p.area.W, p.area.H) // the new top, before the cursor is taken in its frame
	}

	cursor := mouseClamp(p.text, at)
	if p.id.kind == paneChat {
		cursor.Row -= held.top - s.chat.Top() // into the press's frame
	}

	if cursor == s.mouse.sel.cursor && s.mouse.sel.active {
		return false
	}

	s.mouse.sel = selection{active: true, pane: held.pane, anchor: held.anchor, cursor: cursor, top: held.top}
	s.mouse.copyOnLift = true

	return true
}

// edgeScroll is how far a drag scrolls the chat: one row toward the edge the pointer went past, none inside.
func edgeScroll(text layout.Rect, at mousePoint) int {
	switch {
	case at.Row < text.Y:
		return -1
	case at.Row >= text.Y+text.H:
		return 1
	default:
		return 0
	}
}

func (s *session) release() bool {
	s.mouse.held = nil

	if !s.mouse.copyOnLift || !s.mouse.sel.active {
		return false
	}

	s.mouse.copyOnLift = false

	p, ok := s.paneByID(s.mouse.sel.pane)
	if !ok {
		return false
	}

	a, b := s.cells(p)
	if a.Row > b.Row {
		return false
	}

	text := mouseText(p.raw, p.area, mouseSpans(p.text, a, b))
	if text == "" {
		return false
	}

	copyText(s.env.Out, text)
	s.showToast(copiedMessage)

	return true
}

func (s *session) paneByID(id paneID) (pane, bool) {
	for _, p := range s.mouse.panes {
		if p.id == id {
			return p, true
		}
	}

	return pane{}, false
}

// spaceExpands reports whether a space should toggle the focused card: only while the editor is empty, so typing is
// never taken.
func (s *session) spaceExpands(input string) bool {
	if input != " " || s.mouse.focusedCard == "" {
		return false
	}

	ed, ok := editorNode(s.dock)

	return ok && ed.Text == ""
}

// clickCard toggles the card under a press and makes it the card space toggles.
func (s *session) clickCard(id string, count int) bool {
	// Only the first press of a double or triple click toggles, so a quick second click never undoes it.
	if count != 1 {
		return false
	}

	s.chat.Toggle(id)
	s.mouse.focusedCard = id

	return true
}

// onHeader reports whether the press is on a sidebar section header.
func (s *session) onHeader(p pane, at mousePoint) bool {
	return p.id.kind == paneSidebar && s.hotName(at, kindSection) != ""
}

// overlayTarget is a cell of an extension overlay's lines, counted from the first cell of its first line.
type overlayTarget struct {
	node        string
	row, column int
}

// overlayCell is the cell of an extension overlay a press lands on, when pane p is one.
func (s *session) overlayCell(p pane, at mousePoint) (overlayTarget, bool) {
	if p.id.kind != paneModal || s.viewerOpen() || p.id.index >= len(s.mouse.blocks) {
		return overlayTarget{}, false
	}

	node := s.mouse.blocks[p.id.index].Node
	if node == "" || s.env.Click == nil {
		return overlayTarget{}, false
	}

	row := at.Row - p.text.Y
	if source := s.mouse.blocks[p.id.index].Source; row >= 0 && row < len(source) {
		row = source[row]
	}

	return overlayTarget{node: node, row: row, column: at.Col - p.text.X}, true
}

// overlayClick hands a click on an extension's overlay to its component, which acts on the cell as it would on a click
// in a terminal; a click on the border does nothing.
func (s *session) overlayClick(p pane, at mousePoint, count int) bool {
	target, ok := s.overlayCell(p, at)
	if !ok {
		return false
	}

	if mouseInside(p.text, at) {
		s.env.Click(fe.Click{Node: target.node, Row: target.row, Column: target.column, Count: count})
	}

	return true
}

// ownClick takes a click that the model overlay or an image block in the composer owns, and reports whether it did and
// whether the screen changed.
func (s *session) ownClick(p pane, at mousePoint, count int) (handled, changed bool) {
	switch {
	case s.takesClicks():
		return true, s.viewerClick(p, at)
	case s.choose.open && p.id.kind != paneModal:
		return true, s.closeChooser()
	case s.choose.open:
		return true, s.chooserPress(at, count)
	case p.id.kind == paneEditor:
		clicked := s.clickBlock(p, at)

		return clicked, clicked
	default:
		return false, false
	}
}

// mouseMultiClickWindow is how long a press may follow the one before it and still count as its double or triple click.
const mouseMultiClickWindow = 400 * time.Millisecond

const mouseTripleClick = 3

// mouseClicks counts presses on one cell in quick succession. The zero value is ready.
type mouseClicks struct {
	last  time.Time
	x, y  int
	count int
}

// Press records a press at now and returns its place in a run: 1, 2 or 3. A fourth press starts over at 1.
func (c *mouseClicks) Press(now time.Time, x, y int) int {
	again := c.count > 0 && c.count < mouseTripleClick && c.x == x && c.y == y && now.Sub(c.last) <= mouseMultiClickWindow
	if again {
		c.count++
	} else {
		c.count = 1
	}

	c.last, c.x, c.y = now, x, y

	return c.count
}

// Reset forgets the run, as a drag does.
func (c *mouseClicks) Reset() {
	c.count = 0
}

// mouseCoalescer merges wheel turns that arrive faster than the screen is painted. The zero value is ready.
type mouseCoalescer struct {
	pending int
	armed   bool
}

// Add records a turn and reports whether the caller must schedule a Take; false means one is already scheduled.
func (c *mouseCoalescer) Add(delta int) (schedule bool) {
	c.pending += delta

	if c.armed {
		return false
	}

	c.armed = true

	return true
}

// Take returns the turns recorded since the last Take and re-arms the coalescer.
func (c *mouseCoalescer) Take() int {
	delta := c.pending
	c.pending, c.armed = 0, false

	return delta
}

// mouseKind is what a mouseReport says happened.
type mouseKind int

// Report kinds.
const (
	mousePress mouseKind = iota
	mouseRelease
	mouseMove // motion with no button down
	mouseDrag // motion with a button down
	mouseWheel
)

// Buttons, as the terminal numbers them.
const (
	mouseLeft = iota
	mouseMiddle
	mouseRight
	mouseNone
)

const (
	mousePrefix = "\x1b[<"

	mouseMaskButton = 3
	mouseBitShift   = 4
	mouseBitAlt     = 8
	mouseBitCtrl    = 16
	mouseBitMotion  = 32
	mouseBitWheel   = 64
	mouseBitExtra   = 128 // buttons 8 to 11, such as back and forward
	mouseFields     = 3   // button, column, row
)

// mouseEvent is one SGR mouse mouseReport. X and Y count from 0.
type mouseEvent struct {
	Kind       mouseKind
	Button     int
	X, Y       int
	Delta      int // mouseWheel only: -1 up, 1 down, 0 for a horizontal turn
	Shift, Alt bool
	Ctrl       bool
}

// mouseIsMouse reports whether data is an SGR mouse mouseReport, however damaged.
func mouseIsMouse(data string) bool {
	return strings.HasPrefix(data, mousePrefix)
}

// mouseParse reads every SGR mouseReport in data (a terminal may batch several) and reports whether data was mouse
// input at all; a damaged mouseReport is skipped.
func mouseParse(data string) ([]mouseEvent, bool) {
	if !mouseIsMouse(data) {
		return nil, false
	}

	var events []mouseEvent

	for data != "" {
		data = strings.TrimPrefix(data, mousePrefix)

		end := strings.IndexAny(data, "Mm")
		if end < 0 {
			break
		}

		if event, ok := mouseReport(data[:end], data[end] == 'm'); ok {
			events = append(events, event)
		}

		data = data[end+1:]
		if !mouseIsMouse(data) {
			break
		}
	}

	return events, true
}

func mouseReport(body string, released bool) (mouseEvent, bool) {
	parts := strings.Split(body, ";")
	if len(parts) != mouseFields {
		return mouseEvent{}, false
	}

	var numbers [mouseFields]int

	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return mouseEvent{}, false
		}

		numbers[i] = n
	}

	code := numbers[0]
	if code&mouseBitExtra != 0 {
		return mouseEvent{}, false
	}

	event := mouseEvent{
		Button: code & mouseMaskButton, X: max(0, numbers[1]-1), Y: max(0, numbers[2]-1),
		Shift: code&mouseBitShift != 0, Alt: code&mouseBitAlt != 0, Ctrl: code&mouseBitCtrl != 0,
	}

	if code&mouseBitWheel != 0 {
		event.Kind, event.Button, event.Delta = mouseWheel, mouseNone, mouseWheelDelta(code&mouseMaskButton)

		return event, true
	}

	event.Kind = mouseKindOf(code&mouseBitMotion != 0, event.Button, released)

	return event, true
}

func mouseWheelDelta(button int) int {
	switch button {
	case mouseLeft:
		return -1
	case mouseMiddle:
		return 1
	default:
		return 0
	}
}

func mouseKindOf(motion bool, button int, released bool) mouseKind {
	switch {
	case motion && button == mouseNone:
		return mouseMove
	case motion:
		return mouseDrag
	case released:
		return mouseRelease
	default:
		return mousePress
	}
}

// mousePoint is a screen cell.
type mousePoint struct{ Row, Col int }

// mouseSpan is the cells [From, To) of one screen row.
type mouseSpan struct{ Row, From, To int }

// mouseCell is one grapheme of a row and the columns it covers; a wide rune has W 2.
type mouseCell struct {
	Text   string
	Col, W int
}

// mouseCells splits a row, ANSI sequences ignored, into its graphemes.
func mouseCells(line string) []mouseCell {
	var (
		cells []mouseCell
		state byte
		col   int
	)

	for line != "" {
		seq, width, n, next := ansi.DecodeSequence(line, state, nil)
		state = next
		line = line[n:]

		if width > 0 {
			cells = append(cells, mouseCell{Text: seq, Col: col, W: width})
			col += width
		}
	}

	return cells
}

// mouseClamp moves p into rect.
func mouseClamp(rect layout.Rect, p mousePoint) mousePoint {
	return mousePoint{
		Row: min(max(p.Row, rect.Y), rect.Y+max(rect.H, 1)-1), Col: min(max(p.Col, rect.X), rect.X+max(rect.W, 1)-1),
	}
}

// mouseInside reports whether p lies in rect.
func mouseInside(rect layout.Rect, p mousePoint) bool {
	return p.Row >= rect.Y && p.Row < rect.Y+rect.H && p.Col >= rect.X && p.Col < rect.X+rect.W
}

// mouseSpans is the text selected from a to b, in reading order, confined to rect: the first row runs from its cell to
// the right edge, the last from the left edge through its cell, and rows between are whole.
func mouseSpans(rect layout.Rect, a, b mousePoint) []mouseSpan {
	if rect.W <= 0 || rect.H <= 0 {
		return nil
	}

	start, end := mouseClamp(rect, a), mouseClamp(rect, b)
	if start.Row > end.Row || (start.Row == end.Row && start.Col > end.Col) {
		start, end = end, start
	}

	right := rect.X + rect.W
	spans := make([]mouseSpan, 0, end.Row-start.Row+1)

	for row := start.Row; row <= end.Row; row++ {
		span := mouseSpan{Row: row, From: rect.X, To: right}

		if row == start.Row {
			span.From = start.Col
		}

		if row == end.Row {
			span.To = end.Col + 1
		}

		spans = append(spans, span)
	}

	return spans
}

// mouseSnap widens the columns [from, to) of cells to whole graphemes, keeping only what lies on text.
func mouseSnap(cells []mouseCell, from, to int) (start, end int, ok bool) {
	first, last := -1, -1

	for i, cell := range cells {
		if cell.Col < to && cell.Col+cell.W > from {
			if first < 0 {
				first = i
			}

			last = i
		}
	}

	if first < 0 {
		return 0, 0, false
	}

	return cells[first].Col, cells[last].Col + cells[last].W, true
}

// mouseText extracts the selected cells of rows, which are the lines of rect from rect.Y down, ANSI removed.
func mouseText(rows []string, rect layout.Rect, spans []mouseSpan) string {
	out := make([]string, 0, len(spans))

	for _, span := range spans {
		var line string

		if i := span.Row - rect.Y; i >= 0 && i < len(rows) {
			line = rows[i]
		}

		cells := mouseCells(line)

		from, to, ok := mouseSnap(cells, span.From-rect.X, span.To-rect.X)
		if !ok {
			out = append(out, "")

			continue
		}

		var row strings.Builder

		for _, cell := range cells {
			if cell.Col >= from && cell.Col+cell.W <= to {
				_, _ = row.WriteString(cell.Text) // writes to a [strings.Builder] cannot fail
			}
		}

		out = append(out, strings.TrimRight(row.String(), " "))
	}

	return strings.Join(out, "\n")
}

// mouseHighlight paints the part of line inside span with wrap, which receives the plain text of those cells.
func mouseHighlight(line string, column int, span mouseSpan, wrap func(string) string) string {
	from, to, ok := mouseSnap(mouseCells(line), span.From-column, span.To-column)
	if !ok {
		return line
	}

	width := ansi.StringWidth(line)

	return ansi.Cut(line, 0, from) + wrap(ansi.Strip(ansi.Cut(line, from, to))) + style.Reset + ansi.Cut(line, to, width)
}

type mouseClass int

const (
	mouseSpace mouseClass = iota
	mouseWord
	mouseOther
)

func mouseClassOf(text string) mouseClass {
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			return mouseSpace
		case unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_-./", r):
			return mouseWord
		default:
			return mouseOther
		}
	}

	return mouseSpace
}

// mouseWordAt is the run of like cells (mouseWord characters, spaces or punctuation) around column of line, as screen
// columns relative to the line's start.
func mouseWordAt(line string, column int) (from, to int, ok bool) {
	cells := mouseCells(line)

	at := -1

	for i, cell := range cells {
		if column >= cell.Col && column < cell.Col+cell.W {
			at = i
		}
	}

	if at < 0 {
		return 0, 0, false
	}

	kind := mouseClassOf(cells[at].Text)
	first, last := at, at

	for first > 0 && mouseClassOf(cells[first-1].Text) == kind {
		first--
	}

	for last+1 < len(cells) && mouseClassOf(cells[last+1].Text) == kind {
		last++
	}

	return cells[first].Col, cells[last].Col + cells[last].W, true
}

// mouseLineAt is the text of line without its surrounding spaces, as screen columns relative to the line's start.
func mouseLineAt(line string) (from, to int, ok bool) {
	cells := mouseCells(line)

	first, last := -1, -1

	for i, cell := range cells {
		if mouseClassOf(cell.Text) == mouseSpace {
			continue
		}

		if first < 0 {
			first = i
		}

		last = i
	}

	if first < 0 {
		return 0, 0, false
	}

	return cells[first].Col, cells[last].Col + cells[last].W, true
}

type entry struct {
	id   string
	node fe.Node
}

// nodes is the retained tree of one region, in display order.
type nodes []entry

func (n *nodes) apply(op fe.Op) {
	at := slices.IndexFunc(*n, func(e entry) bool { return e.id == op.ID })

	switch op.Kind {
	case fe.Remove:
		if at >= 0 {
			*n = slices.Delete(*n, at, at+1)
		}
	case fe.Update:
		if at >= 0 {
			(*n)[at].node = op.Node

			return
		}

		fallthrough
	case fe.Insert:
		if at >= 0 {
			*n = slices.Delete(*n, at, at+1)
		}

		*n = slices.Insert(*n, min(max(op.Index, 0), len(*n)), entry{id: op.ID, node: op.Node})
	default:
	}
}

// frame is the geometry for the dock's current height, with the dock's lines.
func (s *session) frame() (geo layout.Geometry, lines, popup []string) {
	if layoutVariant != "" {
		return s.variantFrame()
	}

	base := s.geometry(0)
	lines, popup = s.dockView(base.Editor.W)
	rows := max(len(lines), layout.EditorRows)

	if o, ok := s.dockedOverlay(); ok {
		lines = make([]string, len(dialog.Docked(s.palette, o, dockRect(base).W).Lines))
		rows = max(len(lines), layout.EditorRows)

		if base.Composer.W > 0 {
			rows = max(0, len(lines)-layout.BorderRows) // the overlay takes the composer's place, borders included
		}
	}

	geo = s.geometry(rows)
	s.compact = geo.Compact
	s.vgeo = variantGeo{composer: geo.Editor}

	return geo, lines, popup
}

// variantFrame is [session.frame] for the prototype layouts.
func (s *session) variantFrame() (geo layout.Geometry, lines, popup []string) {
	width := layout.ComputeFor(s.columns, s.rows, 0, s.sidebarWidth()).Chat.W
	o, docked := s.dockedOverlay()

	dockW := width
	if !docked {
		dockW = variantDockWidth(width)
	}

	lines, popup = s.dockView(dockW)

	s.dockHints, s.waitHints = "", nil

	if docked {
		lines = make([]string, len(s.boxDockLines(s.boxDocked(o), width).Lines)+boxDockGap())
	} else if w, waits := s.waiting(width - waitingFrame); waits {
		lines = make([]string, len(s.waitingBlock(w, width).Lines)+boxDockGap())
		s.waitHints = w.Hints
		docked = true
	}

	foot := s.currentFooter()

	rows := max(len(lines), layout.EditorRows)
	if mixLayout() && !docked {
		rows = max(len(lines), editor.MinTextRows)
	}

	if style.Pi {
		rows = max(len(lines), 1)
	}

	geo = layout.ComputeFor(s.columns, s.rows, rows+s.variantExtra(foot, width, rows, docked), s.sidebarWidth())
	s.compact = geo.Compact
	geo, s.vgeo = s.variantGeometry(geo, foot, docked)

	return geo, lines, popup
}

// segment is text placed at a column of a row.
type segment struct {
	column int
	text   string
}

// paint writes the rows that changed since the last paint.
func (s *session) paint() error {
	if s.suspended || s.closed || s.env.Out == nil {
		return nil
	}

	rows := s.compose()
	if slices.Equal(rows, s.painted) {
		return nil
	}

	out := []string{"\x1b[?2026h"}

	if s.painted == nil {
		out = append(out, "\x1b[2J")
	}

	for i, row := range rows {
		if s.painted != nil && s.painted[i] == row {
			continue
		}

		out = append(out, fmt.Sprintf("\x1b[%d;1H%s", i+1, row))
	}

	out = append(out, "\x1b[?2026l")

	s.painted = rows

	_, err := io.WriteString(s.env.Out, strings.Join(out, ""))
	if err != nil {
		return fmt.Errorf("paint frame: %w", err)
	}

	return nil
}

// paneAreas are the chat's scrollable area, one cell wider than the chat for the scrollbar the geometry leaves room
// for, and the part of the sidebar that selects, its gutter taken off.
func paneAreas(geo layout.Geometry) (scrollable, barText layout.Rect) {
	scrollable, barText = geo.Chat, geo.Sidebar
	scrollable.W++
	barText.W = max(0, barText.W-sidebarGutter)

	return scrollable, barText
}

// composerFrame is the composer layout's frame around the editor, or nil when the layout has none or a docked overlay
// stands in the editor's place.
func (s *session) composerFrame(geo layout.Geometry, foot fe.Footer) []string {
	if _, docked := s.dockedOverlay(); geo.Composer.H == 0 || docked || s.waitingNow() {
		return nil
	}

	width := max(0, geo.Composer.W-layout.ComposerChrome)

	return layout.Composer(s.palette, geo.Composer, sidebar.HeaderDetails(s.palette, foot, s.live.view(), width))
}

//nolint:funlen,cyclop,gocognit // one branch per case it draws
func (s *session) compose() []string {
	geo, dockRows, popup := s.frame()
	grid := make([][]segment, s.rows)
	s.dockArea = dockRect(geo)

	put := func(r layout.Rect, lines []string, tail bool) {
		shown := fit(r, lines)
		if tail {
			shown = fitTail(r, lines)
		}

		for i, line := range shown {
			grid[r.Y+i] = append(grid[r.Y+i], segment{column: r.X, text: line + style.Reset})
		}
	}

	s.mouse.panes = s.mouse.panes[:0]

	// putPane is put for an area the pointer can select in; text is the part that selects.
	putPane := func(id paneID, area, text layout.Rect, lines []string, tail bool) {
		raw := fit(area, lines)
		if tail {
			raw = fitTail(area, lines)
		}

		put(area, s.register(pane{id: paneID{kind: id.kind}, area: area, text: text, raw: raw}), false)
	}

	s.hot.Reset()

	foot := s.currentFooter()

	s.prepareChat(foot)

	if geo.Compact && geo.Header.H > 0 {
		details := sidebar.HeaderDetails(s.palette, foot, s.live.view(), geo.Header.W)
		if layoutVariant == variantDock {
			details = s.variantHeader(foot, geo.Header.W)
		}

		put(geo.Header, []string{layout.Header(s.palette, geo.Header.W, details)}, false)
	}

	if frame := s.composerFrame(geo, foot); frame != nil {
		put(geo.Composer, frame, false)
	}

	scrollable, barText := paneAreas(geo)

	putPane(paneID{kind: paneChat}, scrollable, geo.Chat, s.chat.Render(geo.Chat.W, geo.Chat.H), false)
	putPane(paneID{kind: paneSidebar}, geo.Sidebar, barText, s.sidebarRows(geo.Sidebar, foot), false)

	if s.vgeo.card != nil {
		put(s.vgeo.composer, s.vgeo.card, false)
	} else {
		putPane(paneID{kind: paneEditor}, s.vgeo.composer, s.vgeo.composer, dockRows, true)
	}

	s.putVariant(geo, s.vgeo, foot, put)
	s.registerHot(scrollable, geo.Sidebar)

	if style.Pi && geo.Status.H > 1 {
		//nolint:mnd // the two status rows inside the border
		rows := layout.Rect{X: geo.Status.X + 1, Y: geo.Status.Bottom() - 2, W: max(0, geo.Status.W-2), H: 2}
		put(rows, s.piFooter(foot, rows.W), false)
	} else if geo.Status.H > 0 {
		status := layout.Rect{X: geo.Status.X + 1, Y: geo.Status.Bottom() - 1, W: max(0, geo.Status.W-1), H: 1}
		put(status, []string{s.helpRow(foot, status)}, false)

		if layoutVariant == variantLine && geo.Status.H > 1 {
			info := layout.Rect{X: status.X, Y: status.Y - 1, W: status.W, H: 1}
			put(info, []string{s.variantStatus(foot, info.W)}, false)
		}
	}

	s.putPopup(grid, layout.Popup(geo, len(popup)), popup)

	s.putModals(grid)
	s.putToast(grid, geo)
	s.hot.Prune()

	return joinRows(grid)
}

// prepareChat gives the chat what the frame draws: the hovered card, the footer and the working indicator.
func (s *session) prepareChat(foot fe.Footer) {
	s.chat.SetHover(s.hot.HoverOf(kindCard))
	s.chat.SetFooter(foot)
	s.chat.SetWaiting(s.waitingTool())

	if s.waitingNow() { // the agent waits for the user, it does not work
		s.chat.SetWorking("")
	} else {
		s.chat.SetWorking(s.workingRow())
	}

	s.chat.SetSpinner(s.spinner())

	if style.Mix {
		s.chat.SetWork(runStatuses(s.live.view()), bgCommands(foot))
	}
}

// registerHot registers the clickable runs of the chat and the sidebar at their screen cells: a chat entry is clickable
// on every row it covers.
func (s *session) registerHot(column, bar layout.Rect) {
	for row := range column.H {
		if id, ok := s.chat.Target(row); ok {
			s.hot.Add(hotTarget{ID: hotID(kindCard, id), Row: column.Y + row, From: column.X, To: column.X + column.W})
		}
	}

	for _, hit := range s.bar.Hits() {
		id := hotID(kindSection, hit.Section)
		if hit.Skill != "" {
			id = hotID(kindSkill, hit.Skill)
		}

		if hit.Quota {
			id = hotID(kindQuota, quotaTarget)
		}

		if hit.Agents {
			id = hotID(kindAgents, agentsTarget)
		}

		s.hot.Add(hotTarget{ID: id, Row: bar.Y + hit.Row, From: bar.X + hit.From, To: bar.X + min(hit.To, bar.W)})
	}
}

// putPopup draws the autocomplete list over the chat in area, restyled as the shared S5 list: selected row on a SelBg
// band with a ▸ prefix, descriptions cut with an ellipsis, and the position counter right-aligned in the meta column.
func (s *session) putPopup(grid [][]segment, area layout.Rect, popup []string) {
	if area.H <= 0 {
		return
	}

	lines := s.stylePopup(popup[:area.H], area.W)
	for i, line := range lines {
		rendered := ansi.Truncate(line, area.W, style.Ellipsis)
		padding := strings.Repeat(" ", max(0, area.W-ansi.StringWidth(rendered)))
		grid[area.Y+i] = cover(grid[area.Y+i], area.X, rendered+style.Reset+padding, s.columns)
	}
}

var popupCounter = regexp.MustCompile(`\(?(\d+)/(\d+)\)?`)

// stylePopup turns PiG's autocomplete rows into the shared list look.
func (s *session) stylePopup(lines []string, width int) []string {
	out := make([]string, len(lines))

	for i, raw := range lines {
		plain := ansi.Strip(raw)
		selected := strings.Contains(plain, "→")
		plain = strings.Replace(plain, "→", "", 1)

		if m := popupCounter.FindStringSubmatch(plain); m != nil && len(strings.Fields(plain)) == 1 {
			counter := m[1] + "/" + m[2]
			counter = s.palette.Fg(style.TextMuted, counter)
			out[i] = strings.Repeat(" ", max(0, width-ansi.StringWidth(counter)-1)) + counter + " "

			continue
		}

		text := strings.TrimLeft(plain, " ")
		if selected {
			text = style.ListCursor + " " + text
			text = truncate.End(text, max(1, width-1))
			out[i] = s.palette.Fill(style.SelBg, style.SelFg, truncate.End(text, width-1)+" ")

			continue
		}

		text = "  " + truncate.End(text, max(1, width-1))
		out[i] = s.palette.Fg(style.TextMuted, text)
	}

	return out
}

// joinRows turns the grid into the escape sequence that draws each row.
func joinRows(grid [][]segment) []string {
	rows := make([]string, len(grid))

	for i, segments := range grid {
		parts := []string{"\x1b[2K"}

		for _, seg := range segments {
			parts = append(parts, fmt.Sprintf("\x1b[%dG%s", seg.column+1, seg.text))
		}

		rows[i] = strings.Join(parts, "")
	}

	return rows
}

// surfaceWarning shows an extension's warning or error notice as a toast, once, while the transcript has no
// conversation yet: the chat leaves those notices out.
func (s *session) surfaceWarning(op fe.Op) {
	toast, ok := op.Node.(fe.Toast)
	if !ok || toast.Level == fe.ToastInfo || toast.Source == "" || toast.Source == hostSource {
		return
	}

	if s.chat.Started() || s.mouse.seenToasts[op.ID] {
		return
	}

	if s.mouse.seenToasts == nil {
		s.mouse.seenToasts = map[string]bool{}
	}

	s.mouse.seenToasts[op.ID] = true

	text := toast.Text
	if text == "" {
		text = ansi.Strip(strings.Join(toast.Lines, " "))
	}

	text = strings.Join(strings.Fields(text), " ")
	s.showLevelToast(text, toast.Level)
}

// currentFooter is the footer PiG mounted in the dock or the transcript, else the last one seen.
func (s *session) currentFooter() fe.Footer {
	foot, ok := footer(s.dock)
	if !ok {
		foot, ok = s.chat.Footer()
	}

	if ok {
		s.foot = foot
	}

	if data := s.live.state.Context; data != nil && data.Window > 0 {
		s.foot.ContextUsage = fe.ContextUsage{
			Tokens: data.Used, ContextWindow: data.Window,
			Percent: float64(data.Used) * 100 / float64(data.Window),
		}
	}

	return s.foot
}

// dockRect is where a docked overlay draws: the editor's place, or in the composer layout the whole composer, so the
// overlay spans the column the chat reads in.
func dockRect(geo layout.Geometry) layout.Rect {
	if geo.Composer.W > 0 {
		return geo.Composer
	}

	return geo.Editor
}

// geometry is the frame's layout for an editor editorRows tall: the composer layout when the settings ask for it,
// else the sidebar layout, which falls back to the compact one when the sidebar is off or does not fit.
func (s *session) geometry(editorRows int) layout.Geometry {
	if s.live.cfg.ComposerLayout() {
		return layout.ComputeComposer(s.columns, s.rows, editorRows)
	}

	return layout.ComputeFor(s.columns, s.rows, editorRows, s.sidebarWidth())
}

// sidebarWidth is the configured width of the sidebar, 0 when the setting keeps it away.
func (s *session) sidebarWidth() int {
	if layoutVariant != "" || !s.live.cfg.SidebarAllowed() {
		return 0
	}

	return s.live.cfg.SidebarCells()
}

type paneKind int

const (
	paneChat paneKind = iota + 1
	paneSidebar
	paneEditor
	paneModal
)

// paneID names a pane across frames; index tells modals apart.
type paneID struct {
	kind  paneKind
	index int
}

// pane is one area of the last frame that mouse input can land on.
type pane struct {
	id   paneID
	area layout.Rect // everything the pane drew
	text layout.Rect // the part that can be selected: no gutter, scrollbar or border
	raw  []string    // the rows as drawn, before any highlight, one per row of area
}

// sidebarGutter is the right edge of the sidebar that holds the scrollbar and the gap.
const sidebarGutter = 2

// selection is the text a drag marked, in screen cells, in one pane.
type selection struct {
	active         bool
	pane           paneID
	anchor, cursor mousePoint
	top            int
}

// cells is the selection in today's screen cells: a chat selection shifts by how far the chat scrolled since, and an
// end that scrolled out of the pane sits on the pane's edge.
func (s *session) cells(p pane) (a, b mousePoint) {
	sel := s.mouse.sel
	if p.id.kind != paneChat {
		return sel.anchor, sel.cursor
	}

	shift := sel.top - s.chat.Top()
	a, b = sel.anchor, sel.cursor
	a.Row, b.Row = a.Row+shift, b.Row+shift

	if a.Row > b.Row || (a.Row == b.Row && a.Col > b.Col) {
		a, b = b, a
	}

	if a.Row < p.text.Y {
		a = mousePoint{Row: p.text.Y, Col: p.text.X}
	}

	if last := p.text.Y + p.text.H - 1; b.Row > last {
		b = mousePoint{Row: last, Col: p.text.X + p.text.W - 1}
	}

	return a, b
}

// fitTail is fit keeping the last rows.
func fitTail(area layout.Rect, lines []string) []string {
	return fit(area, lines[max(0, len(lines)-area.H):])
}

// fit cuts lines to what an area shows: the first rows, each no wider than the area.
func fit(area layout.Rect, lines []string) []string {
	out := make([]string, 0, min(len(lines), area.H))

	for i := 0; i < len(lines) && i < area.H; i++ {
		out = append(out, ansi.Truncate(lines[i], area.W, ""))
	}

	return out
}

// register records p for hit testing and returns its rows with the selection painted.
func (s *session) register(p pane) []string {
	s.mouse.panes = append(s.mouse.panes, p)

	if !s.mouse.sel.active || s.mouse.sel.pane != p.id {
		return p.raw
	}

	a, b := s.cells(p)
	if a.Row > b.Row {
		return p.raw // the selected text scrolled out of view
	}

	spans := mouseSpans(p.text, a, b)
	out := make([]string, len(p.raw))
	copy(out, p.raw)

	for _, span := range spans {
		if i := span.Row - p.area.Y; i >= 0 && i < len(out) {
			out[i] = mouseHighlight(out[i], p.area.X, span, s.highlightText)
		}
	}

	return out
}

// highlightText paints selected text on SelFg over SelBg.
func (s *session) highlightText(text string) string {
	return s.palette.Fill(style.SelBg, style.SelFg, text)
}

// paneAt finds the topmost pane under p; while a dialog is open only dialogs can be hit.
func (s *session) paneAt(p mousePoint) (pane, bool) {
	modal := false

	for _, candidate := range s.mouse.panes {
		modal = modal || candidate.id.kind == paneModal
	}

	for _, candidate := range slices.Backward(s.mouse.panes) {
		if modal && candidate.id.kind != paneModal {
			continue
		}

		if mouseInside(candidate.area, p) {
			return candidate, true
		}
	}

	return pane{}, false
}

// blockPane is the pane of dialog block i; a framed block selects inside its border.
func blockPane(i int, block dialog.Block, columns int) pane {
	area := layout.Rect{X: block.X, Y: block.Y, W: min(blockWidth(block), max(0, columns-block.X)), H: len(block.Lines)}
	text := area

	if len(block.Lines) > 0 && strings.HasPrefix(ansi.Strip(block.Lines[0]), style.FrameTopLeft) {
		text = layout.Rect{X: area.X + 1, Y: area.Y + 1, W: max(0, area.W-borderCells), H: max(0, area.H-borderCells)}
	}

	return pane{id: paneID{kind: paneModal, index: i}, area: area, text: text, raw: fit(area, block.Lines)}
}

const borderCells = 2

func blockWidth(block dialog.Block) int {
	most := 0
	for _, line := range block.Lines {
		most = max(most, ansi.StringWidth(line))
	}

	return most
}

// modalPane is the topmost dialog pane, which the wheel scrolls while the pointer is elsewhere.
func (s *session) modalPane() (pane, bool) {
	for _, candidate := range slices.Backward(s.mouse.panes) {
		if candidate.id.kind == paneModal {
			return candidate, true
		}
	}

	return pane{}, false
}

const (
	// pendingLife is how long a request to PiG counts as the node's state: PiG shows its result a frame later, and keys
	// typed before that frame still build on it.
	pendingLife = 400 * time.Millisecond

	fedLife     = time.Second            // how long the keys of a filter action stay expected
	filterDelay = 30 * time.Millisecond  // typing pauses this long before the filter is sent
	fedWindow   = 150 * time.Millisecond // how long after an action the plain keys are PiG's own
	fedPerKey   = 4 * time.Millisecond   // added to that window for each key a highlight makes PiG feed back
	flightBase  = 200 * time.Millisecond // how long a highlight is assumed in flight, plus fedPerKey for each key
	minTabs     = 2                      // a single view needs no tabs
)

// pickerState is what the frontend remembers about the selector or settings PiG shows: the filter text it edits itself
// (PiG only takes a whole query), and what it asked PiG for that no frame shows yet.
type pickerState struct {
	node   string // id and kind of the node the fields belong to
	filter editor.Field
	typed  time.Time // when the filter was last edited here

	sent        string    // the query PiG was last asked for
	fed         []string  // the keys of a filter action that PiG has yet to feed back
	fedUntil    time.Time // when those keys stop being expected
	filterNode  string    // the node a scheduled filter is for
	filterTimer *time.Timer

	target   string // item a highlight was asked for
	targetAt time.Time

	// A jump is in flight while PiG feeds back the keys of a highlight; a move asked meanwhile waits in queued, so two
	// highlights never overlap and overshoot (a key past an end would wrap the list round).
	flight      string
	flightUntil time.Time
	queued      string

	set settingsUI
}

// isPickerEntry reports a dock entry that is PiG's selector or settings list.
func isPickerEntry(e entry) bool {
	switch e.node.(type) {
	case fe.Selector, fe.Settings:
		return true
	default:
		return false
	}
}

// pickerNode is the dock's selector or settings node.
func (s *session) pickerNode() (id string, node fe.Node, ok bool) {
	for _, e := range s.dock {
		switch e.node.(type) {
		case fe.Selector, fe.Settings:
			return e.id, e.node, true
		default:
		}
	}

	if s.localSettings {
		return localSettingsID, s.localSettingsNode(), true
	}

	return "", nil, false
}

// syncFilter makes the filter field follow PiG's query unless it was edited here a moment ago.
func (s *session) syncFilter(node, query string) {
	p := &s.picker
	if p.node != node {
		p.node, p.filter, p.target, p.typed = node, editor.NewField(query), "", time.Time{}
		p.sent = query

		return
	}

	if p.filter.String() != query && time.Since(p.typed) > pendingLife {
		p.filter, p.sent = editor.NewField(query), query
	}
}

// filterInput is the filter field as the dialog draws it.
func (s *session) filterInput() *dialog.Input {
	f := s.picker.filter

	return &dialog.Input{Text: f.String(), Cursor: f.Cursor, Anchor: f.Anchor}
}

// current is the item a move starts from: the one a highlight was just asked for, else PiG's selection.
func (s *session) current(selected string) string {
	if s.picker.target != "" && (s.inFlight(selected) || time.Since(s.picker.targetAt) < pendingLife) {
		return s.picker.target
	}

	return selected
}

// inFlight reports a highlight whose keys PiG has yet to apply: its target is not selected and its time is not up.
func (s *session) inFlight(selected string) bool {
	p := &s.picker

	return p.flight != "" && selected != p.flight && time.Now().Before(p.flightUntil)
}

// settle sends the move that waited for the last highlight to land; it runs on every frame of a selector.
func (s *session) settle(node string, n fe.Selector) {
	p := &s.picker
	if p.queued == "" || s.inFlight(n.Selected) {
		return
	}

	item := p.queued
	p.queued, p.flight = "", ""

	s.highlightFrom(node, n, item)
}

// highlight asks PiG to move its selection to item, or queues the ask while an earlier highlight is in flight.
func (s *session) highlight(node string, n fe.Selector, item string) {
	p := &s.picker
	p.target, p.targetAt = item, time.Now()

	if s.inFlight(n.Selected) {
		p.queued = item

		return
	}

	s.highlightFrom(node, n, item)
}

// highlightFrom sends the Highlight action; PiG feeds one arrow key back for each row between the selection and item.
func (s *session) highlightFrom(node string, n fe.Selector, item string) {
	p := &s.picker
	at := slices.IndexFunc(n.Items, func(it fe.SelectorItem) bool { return it.ID == n.Selected })
	to := slices.IndexFunc(n.Items, func(it fe.SelectorItem) bool { return it.ID == item })
	keysBack := 0

	if at >= 0 && to >= 0 {
		keysBack = max(at-to, to-at)
	}

	p.flight, p.flightUntil = item, time.Now().Add(flightBase+time.Duration(keysBack)*fedPerKey)
	s.actKeys(fe.Action{Node: node, Kind: fe.Highlight, Item: item}, keysBack)
}

// navKeys are the plain keys PiG feeds to move, choose, close or switch tabs.
//
//nolint:gochecknoglobals // fixed key set
var navKeys = map[string]bool{"\x1b[A": true, "\x1b[B": true, "\r": true, "\x1b": true, "\t": true, "\x1b[Z": true}

// act asks PiG to act on a selector or settings node.
func (s *session) act(action fe.Action) { s.actKeys(action, 0) }

// actKeys is act for an action that makes PiG feed back keysBack more keys than a single press would.
func (s *session) actKeys(action fe.Action, keysBack int) {
	if action.Node == localSettingsID {
		s.actLocal(action)

		return
	}

	now := time.Now()
	p := &s.picker

	if action.Kind == fe.Filter {
		if now.After(p.fedUntil) {
			p.fed = nil
		}

		p.fed = append(p.fed, filterKeys(p.sent, action.Value)...)
		p.sent, p.fedUntil = action.Value, now.Add(fedLife)
	}

	s.fedUntil = now.Add(fedWindow + time.Duration(keysBack)*fedPerKey)
	s.env.Act(action)
}

// filterKeys are the keys PiG feeds to turn the query old into next: backspaces for what differs, then the new text.
func filterKeys(old, next string) []string {
	from, to := []rune(old), []rune(next)
	common := 0

	for common < len(from) && common < len(to) && from[common] == to[common] {
		common++
	}

	out := make([]string, 0, len(from)+len(to)-2*common)

	for range len(from) - common {
		out = append(out, "\x7f")
	}

	for _, r := range to[common:] {
		out = append(out, string(r))
	}

	return out
}

// isFed reports a key PiG fed itself for an action: the next of a filter's characters and backspaces, or a plain
// navigation key just after any action.
func (s *session) isFed(input string, node fe.Node) bool {
	p := &s.picker

	if len(p.fed) > 0 && time.Now().Before(p.fedUntil) && (p.fed[0] == input || input == "\x08" && p.fed[0] == "\x7f") {
		p.fed = p.fed[1:]

		return true
	}

	if sel, ok := node.(fe.Selector); ok && navKeys[input] && s.nativeOrder(sel) {
		return true
	}

	return time.Now().Before(s.fedUntil) && navKeys[input]
}

// nativeOrder reports a selector drawn in PiG's own order, whose plain keys PiG can handle itself: one move for each
// key, with no highlight to send and none to echo.
func (s *session) nativeOrder(n fe.Selector) bool {
	arranged := s.themePicker(n)

	return slices.EqualFunc(n.Items, arranged.Items, func(a, b fe.SelectorItem) bool { return a.ID == b.ID })
}

// scheduleFilter asks PiG for the filter field's text once typing pauses, so a burst of keys is one action.
func (s *session) scheduleFilter(node string) {
	p := &s.picker
	p.filterNode = node

	if p.filterTimer != nil {
		p.filterTimer.Stop()
	}

	p.filterTimer = time.AfterFunc(filterDelay, s.flushFilter)
}

// flushFilter sends the pending filter, unless the dialog it was typed in has gone.
func (s *session) flushFilter() {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, _, ok := s.pickerNode()
	if s.closed || !ok || id != s.picker.filterNode {
		return
	}

	s.act(fe.Action{Node: id, Kind: fe.Filter, Value: s.picker.filter.String()})
}

// pickerInput takes the keys while a selector or settings list shows; PiG's own handling does not read every key form
// the kitty protocol sends, so the frontend decodes them and drives PiG through Env.Act.
func (s *session) pickerInput(input string) bool {
	id, node, ok := s.pickerNode()
	if !ok || s.env.Act == nil || s.isFed(input, node) {
		return false
	}

	key, isKey := keys.Parse(input)
	if !isKey {
		return false
	}

	if key.Release {
		return true
	}

	switch n := node.(type) {
	case fe.Selector:
		return s.selectorKey(id, n, key)
	case fe.Settings:
		return s.settingsKey(id, n, key)
	default:
		return false
	}
}

// filterKey edits the filter field with a key and, when the text changed, asks PiG to filter by it.
func (s *session) filterKey(node string, key keys.Key) bool {
	p := &s.picker

	switch {
	case key.Char("c") && p.filter.HasSelection():
		s.copySelection(p.filter)

		return true
	case key.Char("x") && p.filter.HasSelection():
		s.copySelection(p.filter)
		p.filter.DeleteSelection()
	default:
		before := p.filter.String()

		if !p.filter.Press(key) {
			return false
		}

		p.typed = time.Now()

		if p.filter.String() == before {
			return true
		}
	}

	p.typed = time.Now()

	s.scheduleFilter(node)

	return true
}

// selectorKey drives a PiG selector.
//
//nolint:cyclop // one branch per key of the selector
func (s *session) selectorKey(id string, n fe.Selector, key keys.Key) bool {
	s.syncFilter(id+"/selector", n.Query)

	switch {
	case n.Confirm != "":
		return s.confirmKey(id, key)
	case dialog.Numbered(n) && key.Name == keys.Text && !key.Ctrl && !key.Alt && len(key.Text) == 1 &&
		key.Text >= "1" && int(key.Text[0]-'0') <= len(n.Items):
		s.act(fe.Action{Node: id, Kind: fe.Choose, Item: n.Items[key.Text[0]-'1'].ID}) // a digit answers at once
	case key.Char("c"):
		return s.picker.filter.HasSelection() && s.filterKey(id, key)
	case s.selectorCommand(id, n, key):
	case n.Searchable:
		s.filterKey(id, key)
	default:
	}

	return true
}

// selectorCommand carries out the keys that are never filter text: choosing, leaving, moving and switching tabs.
func (s *session) selectorCommand(id string, n fe.Selector, key keys.Key) bool {
	n = s.themePicker(n)

	current := s.current(n.Selected)

	cmd := dialog.Bind(key)

	switch cmd { //nolint:exhaustive // the other commands are filter text or nothing
	case dialog.CmdClose:
		s.act(fe.Action{Node: id, Kind: fe.Dismiss})
	case dialog.CmdSelect:
		s.act(fe.Action{Node: id, Kind: fe.Choose, Item: current})
	case dialog.CmdNextTab, dialog.CmdPrevTab:
		s.switchTab(id, n, tabDelta(key))
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown:
		s.moveSelection(id, n, current, cmd)
	case dialog.CmdTop, dialog.CmdBottom:
		if n.Searchable {
			return false
		}

		s.moveSelection(id, n, current, cmd)
	case dialog.CmdLeft, dialog.CmdRight:
		if n.Searchable || len(n.Tabs) < minTabs {
			return false
		}

		s.switchTab(id, n, tabDelta(key))
	default:
		return false
	}

	return true
}

// tabDelta is -1 for the keys that go back (shift+tab, left) and 1 for the others.
func tabDelta(key keys.Key) int {
	if key.Shift || key.Name == keys.Left {
		return -1
	}

	return 1
}

// confirmKey answers a selector's yes or no question.
func (s *session) confirmKey(id string, key keys.Key) bool {
	switch {
	case key.Char("c"):
		return false
	case key.Name == keys.Enter, key.Plain() && key.Text == "y":
		s.act(fe.Action{Node: id, Kind: fe.Choose})
	case key.Name == keys.Escape, key.Plain() && key.Text == "n":
		s.act(fe.Action{Node: id, Kind: fe.Dismiss})
	default:
	}

	return true
}

// moveSelection highlights the item an arrow, page, home or end command leads to.
func (s *session) moveSelection(node string, n fe.Selector, current string, cmd dialog.Command) {
	at := slices.IndexFunc(n.Items, func(item fe.SelectorItem) bool { return item.ID == current })

	if to := dialog.Step(len(n.Items), at, cmd); to >= 0 {
		s.highlight(node, n, n.Items[to].ID)
	}
}

// switchTab shows the tab delta places from the current one, wrapping around.
func (s *session) switchTab(id string, n fe.Selector, delta int) {
	if len(n.Tabs) < minTabs {
		return
	}

	at := 0

	for i, tab := range n.Tabs {
		if tab.ID == n.Tab {
			at = i
		}
	}

	next := n.Tabs[(at+delta+len(n.Tabs))%len(n.Tabs)]
	s.act(fe.Action{Node: id, Kind: fe.SwitchTab, Item: next.ID})
}

// themePicker arranges a theme selector as the base24 package describes its themes, and gives the
// modal the swatches to draw; any other selector comes back as it was.
func (s *session) themePicker(n fe.Selector) fe.Selector {
	entries := s.live.themeEntries(s.env.Getenv)
	n = themeArrange(n, entries)
	s.modal.Swatches = nil

	if !s.live.cfg.ShowSwatches() {
		return n
	}

	for _, item := range n.Items {
		if entry, ok := entries[item.ID]; ok && len(entry.Swatch) > 0 {
			if s.modal.Swatches == nil {
				s.modal.Swatches = map[string]string{}
			}

			s.modal.Swatches[item.ID] = style.Swatch(entry.Swatch)
		}
	}

	return n
}

// themeName is the scheme's name for a Base24 theme id, and any other value as it is.
func (s *session) themeName(value string) string {
	if entry, ok := s.live.themeEntries(s.env.Getenv)[value]; ok && entry.Name != "" {
		return entry.Name
	}

	return value
}

// syncPruned gives the Pruned overlay the calls of the live file's prune report.
func (s *session) syncPruned() {
	s.pruned.Calls = nil
	if d := s.live.state.Prune; d != nil {
		s.pruned.Calls = d.Pruned
	}
}

// openPruned shows the Pruned overlay.
func (s *session) openPruned() {
	s.refreshLive()
	s.syncPruned()
	s.pruned.Open()
	s.viewer = viewerPruned
	s.clearHover()
	s.mouse.clearSelection()
}

// prunedInput handles a key while the Pruned overlay is open and reports whether it took it.
func (s *session) prunedInput(input string) bool {
	if keybinds.OpensPruned(input) {
		s.closeViewerAndOverlay()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	act, taken := s.pruned.Key(input)
	if !taken {
		return false
	}

	switch act { //nolint:exhaustive // None does nothing
	case prune.Close:
		s.closeViewerAndOverlay()
	case prune.Bring:
		s.bringBack()
	default: // None
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// prunedClick restores the clicked call.
func (s *session) prunedClick(at mousePoint) bool {
	index, err := strconv.Atoi(s.hotName(at, kindRow))
	if err != nil || !s.pruned.Click(index) {
		return false
	}

	s.bringBack()

	return true
}

// bringBack closes the overlay and asks pig-prune to restore the focused call.
func (s *session) bringBack() {
	id := s.pruned.Target()
	s.closeViewerAndOverlay()

	if id != "" {
		s.sendCommand("/prune restore " + id)
	}
}

// quotaTarget names the hot target of the sidebar's plan usage rows and the help row's quota chip.
const quotaTarget = "plan"

// syncQuota gives the overlay the live file's quota, the clock and the sections the settings hide.
func (s *session) syncQuota() {
	if s.live.state.Quota != nil {
		s.quota.Data = *s.live.state.Quota
	} else {
		s.quota.Data = quota.Data{}
	}

	s.quota.Now, s.quota.Hide = time.Now(), s.live.cfg.HiddenQuotaSections()
}

// openQuota shows the Quota overlay.
func (s *session) openQuota() {
	s.refreshLive()
	s.syncQuota()
	s.quota.Open()
	s.viewer = viewerQuota
	s.clearHover()
	s.mouse.clearSelection()
}

// quotaInput handles a key while the Quota overlay is open and reports whether it took it.
func (s *session) quotaInput(input string) bool {
	if keybinds.OpensQuota(input) {
		s.closeViewerAndOverlay()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	act, taken := s.quota.Key(input)
	if !taken {
		return false
	}

	switch act { //nolint:exhaustive // QuotaNone does nothing
	case quota.Close:
		s.closeViewerAndOverlay()
	case quota.Copy:
		copyText(s.env.Out, s.quota.Text())
		s.showToast("Copied quota to clipboard")
	default:
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// quotaClick folds the clicked section or opens the detail page of the clicked row.
func (s *session) quotaClick(at mousePoint) bool {
	index, err := strconv.Atoi(s.hotName(at, kindRow))
	if err != nil || s.quota.Detailed() {
		return false
	}

	s.quota.Click(index)

	return true
}

// openReport shows one of the report viewers (/tools, /cost, /prompts) from the live file's data.
func (s *session) openReport(title string) {
	s.refreshLive()
	s.syncReport()
	s.reportView.Open(title)
	s.viewer = viewerReport
	s.clearHover()
	s.mouse.clearSelection()
}

// syncReport gives the report viewer the live file's data.
func (s *session) syncReport() {
	s.reportView.Tools = s.live.state.Tools
	s.reportView.Cost = s.live.state.Cost
	s.reportView.Prompt = s.live.state.SystemPrompt
}

// reportInput handles a key while a report viewer is open and reports whether it took it.
func (s *session) reportInput(input string) bool {
	closes, taken := s.reportView.Key(input)
	if !taken {
		return false
	}

	if closes {
		hidden := s.hidesReport(s.reportOverlay)
		s.closeViewer()
		s.mouse.clearSelection()
		_ = s.paint() // a failed repaint is retried by the next one

		return !hidden
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

const (
	// contextReportTitle is the first row of the report screen truffle-core opens for a typed /context.
	contextReportTitle  = "Context"
	quotaReportTitle    = "Quota"
	agentsReportTitle   = "Agents"
	todoReportTitle     = "To-Do"
	prunedReportTitle   = "Pruned Results"
	sessionsReportTitle = "Sessions"
	minReportLines      = 2 // the title row and the close marker
)

// reportTitle is the title of an overlay that is one of the extension's report screens or overlay markers, ""
// otherwise. The last row carries the close marker the extension's report screen draws.
func reportTitle(o fe.Overlay) string {
	if len(o.Lines) < minReportLines {
		return ""
	}

	title := strings.TrimSpace(ansi.Strip(o.Lines[0]))

	switch title {
	case contextReportTitle, report.TitleTools, report.TitleCost, report.TitlePrompts,
		quotaReportTitle, agentsReportTitle, todoReportTitle,
		prunedReportTitle, sessionsReportTitle:
	default:
		return ""
	}

	if !strings.Contains(ansi.Strip(o.Lines[len(o.Lines)-1]), "esc close") {
		return ""
	}

	return title
}

// adoptReport shows a frontend viewer in place of the report screen a typed slash command opened, so every road to the
// report looks the same.
func (s *session) adoptReport() {
	id, title := "", ""

	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok {
			if t := reportTitle(o); t != "" {
				id, title = e.id, t

				break
			}
		}
	}

	if id == "" || id == s.reportOverlay {
		if id == "" {
			s.reportOverlay, s.reportViewer = "", viewerNone
		}

		return
	}

	s.reportOverlay, s.reportViewer = id, viewerNone

	if s.viewerOpen() || s.choose.open {
		return
	}

	s.refreshLive()
	openMarkerOverlay(s, title)
	s.reportViewer = s.viewer
}

// openMarkerOverlay opens the frontend viewer that stands in for the extension marker title.
func openMarkerOverlay(s *session, title string) {
	switch title {
	case contextReportTitle:
		s.openContext()
	case report.TitleTools, report.TitleCost, report.TitlePrompts:
		s.openReport(title)
	case quotaReportTitle:
		s.openQuota()
	case agentsReportTitle:
		s.openAgents()
	case todoReportTitle:
		s.openTodo()
	case prunedReportTitle:
		s.openPruned()
	case sessionsReportTitle:
		s.openSessions()
	default:
	}
}

// hidesReport reports the extension overlay that our viewer stands in for.
func (s *session) hidesReport(id string) bool {
	return id != "" && s.reportOverlay == id && s.reportViewer != viewerNone && s.viewer == s.reportViewer
}

// closeViewerAndOverlay closes the open viewer and, when it stood in for an extension overlay, clicks that overlay
// away: a key the viewer takes never reaches PiG, so the overlay would otherwise stay open undrawn.
func (s *session) closeViewerAndOverlay() bool {
	id := s.reportOverlay
	hidden := s.hidesReport(id)
	was := s.closeViewer()

	if hidden && s.env.Click != nil {
		s.env.Click(fe.Click{Node: id, Row: 0, Column: 0, Count: 1})
	}

	return was
}

// selectionTrust is how long a selection survives a frame that shows other text: PiG applies an Edit a moment after the
// frontend sends it, so the frame right after a key may still show the old text.
const selectionTrust = 500 * time.Millisecond

// composerSel is the selection in PiG's editor, which has none of its own.
type composerSel struct {
	active         bool
	anchor, cursor int
	text           string // the text the offsets belong to, as the frontend last set it
	at             time.Time
}

// span returns the selected units, or an empty range for text that is not the selection's.
func (c composerSel) span(text string) (from, to int) {
	if !c.active || c.text != text {
		return 0, 0
	}

	return min(c.anchor, c.cursor), max(c.anchor, c.cursor)
}

// forgetSelection drops the selection once the editor shows other text than it was made for.
func (s *session) forgetSelection(ed fe.Editor) {
	if s.sel.active && s.sel.text != ed.Text && time.Since(s.sel.at) > selectionTrust {
		s.sel = composerSel{}
	}
}

// composerKey carries out the keys that make or change a selection in the editor and reports whether it took input.
func (s *session) composerKey(input string, ed fe.Editor) bool {
	key, ok := keys.Parse(input)
	if !ok || key.Release || s.env.Edit == nil {
		return false
	}

	base, field := s.composerField(ed)

	if s.blockPress(key, &field, base) {
		return true
	}

	switch {
	case key.Shift && isMove(key):
		field.Press(key)
	case !field.HasSelection():
		return false
	case key.Char("c"):
		s.copySelection(field)

		return true
	case key.Char("x"):
		s.copySelection(field)
		field.DeleteSelection()
	default:
		if !field.Press(key) {
			s.sel = composerSel{}

			return false
		}
	}

	s.applyField(base, field)

	return true
}

// composerField is the editor's text, or the selection's while one is active, as a field that treats an image path as
// one cell when the setting is on.
func (s *session) composerField(ed fe.Editor) (base string, field editor.Field) {
	base, cursor, anchor := ed.Text, ed.Cursor, ed.Cursor
	if s.sel.active {
		base, cursor, anchor = s.sel.text, s.sel.cursor, s.sel.anchor
	}

	field = editor.FieldAt(base, cursor, anchor)
	field.Blocks = s.live.cfg.ImageChips()

	return base, field
}

// blockPress takes a key next to an image block that PiG would treat as many characters, and reports it did.
func (s *session) blockPress(key keys.Key, field *editor.Field, base string) bool {
	if !field.Blocks || !isBlockKey(key) || field.HasSelection() || len(editor.Blocks(base)) == 0 {
		return false
	}

	field.Press(key)
	s.applyField(base, *field)

	return true
}

// isBlockKey is a key whose effect next to an image block differs from PiG's: it must treat the path as one cell.
func isBlockKey(key keys.Key) bool {
	switch key.Name { //nolint:exhaustive // only these four keys
	case keys.Left, keys.Right, keys.Backspace, keys.Delete:
		return true
	default:
		return false
	}
}

func isMove(key keys.Key) bool {
	switch key.Name { //nolint:exhaustive // only the moving keys matter
	case keys.Left, keys.Right, keys.Up, keys.Down, keys.Home, keys.End:
		return true
	default:
		return false
	}
}

func (s *session) copySelection(field editor.Field) {
	copyText(s.env.Out, field.Selected())
	s.showToast(copiedMessage)
}

// applyField sends the field's text and cursor to PiG's editor and remembers its selection.
func (s *session) applyField(base string, field editor.Field) {
	edit, _ := field.Edit(base)
	s.env.Edit(edit)

	s.sel = composerSel{
		active: field.HasSelection(), anchor: field.AnchorUnits(), cursor: field.CursorUnits(),
		text: field.String(), at: time.Now(),
	}

	_ = s.paint() // a failed repaint is retried by the next one
}

const (
	tabsTitle = "Settings"
)

// projectNote marks a row whose value comes from the workspace's project file, which wins over the one the page edits.
const projectNote = "project"

// settingsBlock draws the settings dialog for a PiG settings node.
func (s *session) settingsBlock(id string, n fe.Settings) dialog.Block {
	s.syncFilter(id+"/settings", n.Query)

	tabs := s.settingsTabs(n)
	st := s.settingsState(id, tabs)
	tab, at := st.view(tabs)

	rows := make([]dialog.Row, len(tab.rows))

	for i, r := range tab.rows {
		rows[i] = dialog.Row{
			Title: r.label, Info: s.themeName(r.value), Match: dialog.Matches(r.label, s.picker.filter.String()),
			Header: r.header, Note: r.note,
		}

		rows[i].Modified = s.rowModified(r)
	}

	selected := at
	if st.onTabs || len(rows) == 0 {
		selected = -1
	}

	if st.edit != nil && at < len(rows) {
		rows[at].Edit = &dialog.Input{Text: st.edit.String(), Cursor: st.edit.Cursor, Anchor: st.edit.Anchor}
		rows[at].Info = ""
	}

	names := make([]string, len(tabs))
	for i, t := range tabs {
		names[i] = t.name
	}

	var filter *dialog.Input
	if n.Searchable {
		filter = s.filterInput()
	}

	return s.modal.Tabs(s.palette, id, dialog.Tabs{
		Title: tabsTitle, Names: names, Current: slices.Index(names, tab.name), Rows: rows, Selected: selected,
		Filter: filter, Status: st.status, Note: s.fieldHelp(tab, at), Hints: s.settingsHints(st, tab, at), OnTabs: st.onTabs,
	}, s.dialogArea())
}

func (s *session) fieldHelp(tab setTab, at int) string {
	if at >= len(tab.rows) || s.picker.set.onTabs {
		return ""
	}

	r := tab.rows[at]

	help := ""
	if r.spec != nil {
		help = r.spec.Help
	} else if r.field != nil {
		help = r.field.Help
		if at == tab.first() && r.page.Note != "" {
			help = strings.TrimSpace(help + " " + r.page.Note)
		}

		if r.note == projectNote {
			help = strings.TrimSpace(help + " " + r.page.Project + " sets this and wins; a change here edits the global file.")
		}
	}

	if s.picker.filter.String() != "" {
		help = strings.TrimSpace(r.source + " " + style.DetailSeparator + " " + help)
	}

	return help
}

func (s *session) settingsHints(st *settingsUI, tab setTab, at int) []dialog.Hint {
	if st.edit != nil {
		return []dialog.Hint{{Key: keyEnter, Desc: "apply"}, {Key: keyEsc, Desc: keyCancel}}
	}

	filtering := s.picker.filter.String() != ""

	hints := []dialog.Hint{dialog.HintChoose}
	if filtering {
		hints = append([]dialog.Hint{{Key: keyEsc, Desc: "clear filter"}}, hints...)
	}

	hints = append(hints, dialog.Hint{Key: "tab/shift+tab", Desc: "tabs"})
	if !st.onTabs && at < len(tab.rows) {
		hints = append(hints, settingRowHints(tab.rows[at], filtering)...)
	}

	if !filtering {
		hints = append(hints, dialog.HintClose)
	}

	return hints
}

// settingRowHints are the actions a row takes, in the one settings hint order: change, toggle, then edit.
//
//nolint:revive // filtering suppresses the row actions while the filter owns the keys
func settingRowHints(r setRow, filtering bool) []dialog.Hint {
	var hints []dialog.Hint

	boolean := r.boolean()
	text := r.spec != nil && r.spec.Kind == settings.Text || r.field != nil && r.field.Typed() && !r.numeric()

	if !filtering && !boolean && !text {
		hints = append(hints, dialog.Hint{Key: style.ArrowLeft + "/" + style.Arrow, Desc: "change"})
	}

	if !filtering && boolean {
		hints = append(hints, dialog.Hint{Key: "space", Desc: "toggle"})
	}

	if r.numeric() || text {
		hints = append(hints, dialog.Hint{Key: "enter", Desc: "edit"})
	}

	return hints
}

// settingsKey drives the settings dialog with a key.
func (s *session) settingsKey(id string, n fe.Settings, key keys.Key) bool {
	s.syncFilter(id+"/settings", n.Query)

	tabs := s.settingsTabs(n)
	st := s.settingsState(id, tabs)
	tab, at := st.view(tabs)

	switch {
	case key.Char("c") && !s.picker.filter.HasSelection() && st.edit == nil:
		return false
	case st.edit != nil:
		s.editKey(st, tab.rows[at], key)

		return true
	}

	st.status = ""

	if s.settingsNav(id, st, tabs, key) {
		return true
	}

	if at < len(tab.rows) && s.rowKey(id, st, tab.rows[at], key) {
		return true
	}

	s.filterKey(id, key)

	return true
}

// settingsNav carries out the keys that leave the dialog or move around in it and reports whether the key was one.
func (s *session) settingsNav(id string, st *settingsUI, tabs []setTab, key keys.Key) bool {
	tab, at := st.view(tabs)

	cmd := dialog.Bind(key)

	switch {
	case cmd == dialog.CmdClose:
		s.settingsEscape(id)
	case cmd == dialog.CmdNextTab, cmd == dialog.CmdPrevTab:
		s.stepTab(st, tabs, tabDelta(key))
	case isMoveCommand(cmd) && (cmd != dialog.CmdTop && cmd != dialog.CmdBottom || s.picker.filter.String() == ""):
		s.settingsMove(st, tab, at, cmd)
	default:
		return st.onTabs && s.tabRowKey(st, tabs, key, cmd)
	}

	return true
}

// tabRowKey handles left, right and enter while the tab row has the keys.
func (s *session) tabRowKey(st *settingsUI, tabs []setTab, key keys.Key, cmd dialog.Command) bool {
	switch cmd { //nolint:exhaustive // the other commands are not the tab row's
	case dialog.CmdLeft, dialog.CmdRight:
		s.stepTab(st, tabs, tabDelta(key))
	case dialog.CmdSelect:
		st.onTabs = false
	default:
		return false
	}

	return true
}

// rowKey changes the picked row: enter or space, left and right, a digit typed on a number, backspace or ctrl+r to
// reset one of truffle's own. Space and backspace belong to the filter once it has text.
func (s *session) rowKey(id string, st *settingsUI, row setRow, key keys.Key) bool {
	filtering := s.picker.filter.String() != ""

	switch {
	case key.Name == keys.Enter, key.Plain() && key.Text == " " && !filtering && row.boolean():
		s.activate(id, st, row, 0)
	case (key.Name == keys.Left || key.Name == keys.Right) && !filtering:
		s.activate(id, st, row, tabDelta(key))
	case !row.own():
		return false
	case key.Char("r"):
		s.resetRow(st, row)
	default:
		return false
	}

	return true
}

// settingsEscape clears the filter first, then closes the dialog.
func (s *session) settingsEscape(id string) {
	if s.picker.filter.String() != "" {
		s.picker.filter = editor.NewField("")
		s.picker.typed = time.Now()
		s.scheduleFilter(id)

		return
	}

	s.act(fe.Action{Node: id, Kind: fe.Dismiss})
}

// stepTab shows the tab delta places from the current one, wrapping around.
func (s *session) stepTab(st *settingsUI, tabs []setTab, delta int) {
	at := slices.IndexFunc(tabs, func(t setTab) bool { return t.name == st.tab })
	st.tab = tabs[(at+delta+len(tabs))%len(tabs)].name
}

// settingsMove picks another row; up from the first row moves to the tab row and down from it back.
func (s *session) settingsMove(st *settingsUI, tab setTab, at int, cmd dialog.Command) {
	if st.onTabs {
		if cmd == dialog.CmdDown || cmd == dialog.CmdPageDown {
			st.onTabs = false
		}

		return
	}

	if cmd == dialog.CmdUp && at == tab.first() {
		st.onTabs = true

		return
	}

	if len(tab.rows) == 0 {
		return
	}

	next := dialog.StepOver(len(tab.rows), at, cmd, tab.isHeader)
	if next < 0 {
		return
	}

	st.picked[tab.name] = tab.rows[next].id
}

// activate changes the row: dir 1 for right, -1 for left, 0 for enter, which opens the input of a number or text.
func (s *session) activate(id string, st *settingsUI, row setRow, dir int) {
	if row.field != nil {
		s.activateField(st, row, dir)

		return
	}

	if row.spec == nil {
		s.activateItem(id, st, row, dir)

		return
	}

	if row.spec.Kind == settings.Text && dir != 0 {
		return
	}

	if row.spec.Kind == settings.Text || (row.spec.Kind == settings.Number && dir == 0) {
		field := editor.NewField(row.spec.Value(s.live.cfg))
		field.Anchor = 0
		st.edit = &field

		return
	}

	s.applySpec(st, *row.spec, row.spec.Next(s.live.cfg, cmp.Or(dir, 1)))
}

// activateField changes a field of an extension's page: enter opens the input of a number or a list, left and right
// step a number or flip a switch.
func (s *session) activateField(st *settingsUI, row setRow, dir int) {
	doc := s.live.pages.Read(row.page.File)

	typed := row.field.Type == settings.TypeList || row.field.Type == settings.TypeString

	if typed || (row.field.Type == settings.TypeInt && dir == 0) {
		if dir == 0 {
			field := editor.NewField(row.field.Input(doc))
			field.Anchor = 0
			st.edit = &field
		}

		return
	}

	s.writeField(st, row, row.field.Next(doc, cmp.Or(dir, 1)))
}

// writeField writes v into the page's file, or shows why it cannot; a nil v clears the key.
func (s *session) writeField(st *settingsUI, row setRow, v any) {
	err := settings.ApplyField(*row.page, *row.field, v)
	if err != nil {
		st.status = fmt.Sprintf("Cannot save: %v", err)
	}
}

// activateItem changes a PiG setting: a submenu opens, a value steps through Values.
func (s *session) activateItem(id string, st *settingsUI, row setRow, dir int) {
	item := row.item
	dir = cmp.Or(dir, 1)

	if item.Submenu || len(item.Values) < 2 {
		if dir == 1 {
			s.act(fe.Action{Node: id, Kind: fe.Choose, Item: item.ID})
		}

		return
	}

	at := max(slices.Index(item.Values, row.value), 0)
	next := item.Values[(at+dir+len(item.Values))%len(item.Values)]

	st.pending[item.ID] = pendingValue{value: next, at: time.Now()}
	s.act(fe.Action{Node: id, Kind: fe.SetValue, Item: item.ID, Value: next})
}

// resetRow gives truffle's own setting its default.
func (s *session) resetRow(st *settingsUI, row setRow) {
	if row.field != nil {
		s.writeField(st, row, nil)

		return
	}

	s.change(st, func(cur *settings.Settings) error {
		row.spec.Reset(cur)

		return nil
	})
}

// applySpec sets one of truffle's settings to value.
func (s *session) applySpec(st *settingsUI, spec settings.Spec, value string) {
	s.change(st, func(cur *settings.Settings) error { return spec.Apply(cur, value) })
}

// change edits the settings file with mutate and applies the result at once; an error is shown in the dialog.
func (s *session) change(st *settingsUI, mutate func(*settings.Settings) error) {
	path := s.live.settingsPath(s.env.Getenv)
	if path == "" {
		st.status = "No settings file: the agent directory is unknown"

		return
	}

	cur := settings.Load(path)

	err := mutate(&cur)
	if err != nil {
		st.status = err.Error()

		return
	}

	err = settings.Write(path, cur)
	if err != nil {
		st.status = fmt.Sprintf("Cannot save: %v", err)

		return
	}

	s.applySettings()
}

// editKey types into the open input: enter applies the value, esc leaves it.
func (s *session) editKey(st *settingsUI, row setRow, key keys.Key) {
	switch {
	case key.Name == keys.Escape:
		st.edit, st.status = nil, ""
	case key.Name == keys.Enter:
		s.commitEdit(st, row)
	case key.Char("c") && st.edit.HasSelection():
		s.copySelection(*st.edit)
	case key.Char("x") && st.edit.HasSelection():
		s.copySelection(*st.edit)
		st.edit.DeleteSelection()
	default:
		st.edit.Press(key)
	}
}

// commitEdit applies the typed value, or shows why it is not one.
func (s *session) commitEdit(st *settingsUI, row setRow) {
	value := strings.TrimSpace(st.edit.String())

	if row.field != nil {
		parsed, err := row.field.Parse(value)
		if err != nil {
			st.status = err.Error()

			return
		}

		st.edit, st.status = nil, ""
		s.writeField(st, row, parsed)

		return
	}

	_, err := row.spec.Validate(value)
	if err != nil {
		st.status = err.Error()

		return
	}

	st.edit, st.status = nil, ""
	s.applySpec(st, *row.spec, value)
}

func isMoveCommand(cmd dialog.Command) bool {
	switch cmd { //nolint:exhaustive // only the moving commands
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		return true
	default:
		return false
	}
}

// localSettingsID names the settings view the frontend opens itself.
const localSettingsID = "truffle.settings"

// openSettings shows the tabbed settings dialog on its Truffle tab.
func (s *session) openSettings() {
	s.localSettings = true
	s.picker.filter, s.picker.node = editor.NewField(""), ""
	s.picker.set = settingsUI{
		node: localSettingsID, tab: settings.TabTruffle, picked: map[string]string{}, pending: map[string]pendingValue{},
	}
	s.clearHover()
	s.mouse.clearSelection()
}

// localSettingsNode is the node the dialog is drawn from while it is open: no PiG rows, and a query that follows the
// filter field, which only this view edits.
func (s *session) localSettingsNode() fe.Settings {
	return fe.Settings{Searchable: true, Query: s.picker.filter.String()}
}

// actLocal carries out an action on the local settings view; nothing else it can be asked is PiG's to do.
func (s *session) actLocal(action fe.Action) {
	if action.Kind == fe.Dismiss {
		s.localSettings = false
	}
}

// settingsClick acts on a click in the settings dialog: a tab label, or a row (a second click changes it).
func (s *session) settingsClick(tabHit int, row string, count int) bool {
	id, node, ok := s.pickerNode()
	set, isSettings := node.(fe.Settings)

	if !ok || !isSettings {
		return false
	}

	tabs := s.settingsTabs(set)
	st := s.settingsState(id, tabs)

	if tabHit >= 0 {
		st.tab, st.onTabs = tabs[min(tabHit, len(tabs)-1)].name, false
		st.edit = nil

		return true
	}

	tab, _ := st.view(tabs)

	at, err := strconv.Atoi(row)
	if err != nil || at < 0 || at >= len(tab.rows) || tab.rows[at].header {
		return false
	}

	st.picked[tab.name], st.onTabs, st.edit = tab.rows[at].id, false, nil

	if count > 1 {
		s.activate(id, st, tab.rows[at], 0)
	}

	return true
}

// pickerClick acts on a click in a dialog the frontend owns and reports whether it took it.
func (s *session) pickerClick(p pane, at mousePoint, count int) bool {
	if p.id.kind != paneModal || s.viewerOpen() {
		return false
	}

	block := s.mouse.blocks[p.id.index]

	tab, err := strconv.Atoi(s.hotName(at, kindTab))
	if err == nil {
		return s.settingsClick(tab, "", count)
	}

	if block.List == nil || block.List.Node != "" {
		return false
	}

	s.settingsClick(-1, s.hotName(at, kindRow), count)

	return true
}

// settingsWheel moves the picked row by delta rows.
func (s *session) settingsWheel(delta int) {
	id, node, ok := s.pickerNode()
	set, isSettings := node.(fe.Settings)

	if !ok || !isSettings {
		return
	}

	tabs := s.settingsTabs(set)
	st := s.settingsState(id, tabs)
	tab, at := st.view(tabs)

	cmd := dialog.CmdDown
	if delta < 0 {
		cmd = dialog.CmdUp
	}

	for range max(delta, -delta) {
		s.settingsMove(st, tab, at, cmd)
		tab, at = st.view(tabs)
	}
}

// settingsUI is what the settings dialog remembers: the tab, the row picked in each tab, the value being typed, and the
// values asked of PiG that no frame shows yet.
type settingsUI struct {
	node    string // id of the PiG settings node this state belongs to
	tab     string
	onTabs  bool              // the keys move between tabs instead of rows
	picked  map[string]string // row id picked per tab
	edit    *editor.Field     // the value being typed into the picked row
	status  string            // the last validation error
	pending map[string]pendingValue
}

type pendingValue struct {
	value string
	at    time.Time
}

// setRow is one row of the settings dialog: a PiG setting, one of truffle's own, or a field of an extension's page.
type setRow struct {
	id, label, value, source string
	spec                     *settings.Spec  // set for truffle's own
	item                     *fe.Setting     // set for PiG's
	field                    *settings.Field // set for an extension's, with its page
	page                     *settings.Page
	header                   bool   // a group title of an extension page, which takes no selection
	note                     string // a dim marker before the value, such as projectNote
}

// own reports whether truffle writes the row itself: its own settings and the fields of extension pages.
func (r setRow) own() bool { return r.spec != nil || r.field != nil }

// numeric reports whether the row is typed as a number.
func (r setRow) numeric() bool {
	return (r.spec != nil && r.spec.Kind == settings.Number) || (r.field != nil && r.field.Type == settings.TypeInt)
}

func (r setRow) boolean() bool {
	return r.spec != nil && r.spec.Kind == settings.Bool || r.field != nil && r.field.Type == settings.TypeBool
}

type setTab struct {
	name string
	rows []setRow
}

// settingsTabs groups the settings: PiG's items in PiG's order by tab, then truffle's own.
func (s *session) settingsTabs(n fe.Settings) []setTab {
	query := s.picker.filter.String()
	byName := map[string]*setTab{}
	order := []string{settings.TabGeneral, settings.TabDisplay, settings.TabImages}

	for _, name := range order {
		byName[name] = &setTab{name: name}
	}

	for i := range n.Items {
		item := &n.Items[i]
		tab := byName[settings.TabFor(item.ID)]
		tab.rows = append(tab.rows, setRow{
			id: item.ID, label: item.Label, value: s.shownValue(item), source: tab.name, item: item,
		})
	}

	specs := settings.Specs()
	core := setTab{name: settings.TabTruffle}

	for i := range specs {
		if query != "" && dialog.Matches(specs[i].Label, query) == nil {
			continue
		}

		spec := &specs[i]
		core.rows = append(core.rows, setRow{
			id: spec.ID, label: spec.Label, value: spec.Shown(s.live.cfg), source: core.name, spec: spec,
		})
	}

	var tabs []setTab

	for _, name := range order {
		if len(byName[name].rows) > 0 {
			tabs = append(tabs, *byName[name])
		}
	}

	tabs = append(tabs, core)
	tabs = append(tabs, s.pageTabs(query)...)

	if query == "" {
		return tabs
	}

	var all setTab

	all.name = "Results"
	for _, tab := range tabs {
		all.rows = append(all.rows, tab.rows...)
	}

	return []setTab{all}
}

// pageTabs are the extension pages of the live file, one tab each after Truffle; a query keeps the fields whose
// label matches.
func (s *session) pageTabs(query string) []setTab {
	pages := settings.Sorted(s.live.state.SettingsTabs)
	tabs := make([]setTab, 0, len(pages))

	for i := range pages {
		tabs = append(tabs, setTab{name: pages[i].Title, rows: s.pageRows(&pages[i], query)})
	}

	return tabs
}

// pageRows are the rows of one page: each group's title, while there is no query, then its fields that match it.
func (s *session) pageRows(page *settings.Page, query string) []setRow {
	doc, project := s.live.pages.Read(page.File), settings.Doc{}
	if page.Project != "" {
		project = s.live.pages.Read(page.Project)
	}

	var rows []setRow

	for g := range page.Groups {
		group := &page.Groups[g]
		if query == "" && group.Title != "" && group.Title != page.Title && len(group.Fields) > 0 {
			rows = append(rows, setRow{id: page.ID + "#" + group.Title, label: group.Title, header: true})
		}

		for j := range group.Fields {
			field := &group.Fields[j]
			if query == "" || dialog.Matches(field.Label, query) != nil {
				rows = append(rows, fieldRow(page, field, doc, project))
			}
		}
	}

	return rows
}

// fieldRow is the row of a field: its value in the page's file, or in the project file when that one sets it.
func fieldRow(page *settings.Page, field *settings.Field, doc, project settings.Doc) setRow {
	row := setRow{
		id: page.ID + "/" + field.Key, label: field.Label, value: field.Shown(doc),
		source: page.Title, field: field, page: page,
	}
	if field.Overridden(project) {
		row.value, row.note = field.Shown(project), projectNote
	}

	return row
}

// shownValue is a PiG setting's value, the one just asked for while no frame shows it yet.
func (s *session) shownValue(item *fe.Setting) string {
	if p, ok := s.picker.set.pending[item.ID]; ok && time.Since(p.at) < pendingLife {
		return normalizeSettingValue(p.value)
	}

	return normalizeSettingValue(item.Value)
}

// normalizeSettingValue turns PiG setting values into the dialog's vocabulary: booleans as on/off and lowercase
// enum words such as always trust.
func normalizeSettingValue(value string) string {
	lower := strings.ToLower(strings.TrimSpace(value))

	switch lower {
	case "true":
		return "on"
	case "false":
		return thinkingOff
	}

	if lower == "" {
		return value
	}

	for _, r := range lower {
		if unicode.IsLetter(r) || unicode.IsSpace(r) || r == '-' || r == '_' {
			continue
		}

		return value
	}

	return lower
}

// settingsState keeps the dialog's state for the node, starting over for another one.
func (s *session) settingsState(id string, tabs []setTab) *settingsUI {
	st := &s.picker.set
	if st.node != id {
		*st = settingsUI{node: id, picked: map[string]string{}, pending: map[string]pendingValue{}}
	}

	if !slices.ContainsFunc(tabs, func(t setTab) bool { return t.name == st.tab }) {
		st.tab = tabs[0].name
	}

	return st
}

// view is the tab shown now and the index of its picked row, 0 when none was picked or the pick is gone.
func (st *settingsUI) view(tabs []setTab) (tab setTab, index int) {
	tab = tabs[slices.IndexFunc(tabs, func(t setTab) bool { return t.name == st.tab })]

	index = max(slices.IndexFunc(tab.rows, func(r setRow) bool { return r.id == st.picked[tab.name] }), 0)
	if index < len(tab.rows) && tab.rows[index].header {
		index = max(dialog.StepOver(len(tab.rows), index, dialog.CmdDown, tab.isHeader), 0)
	}

	return tab, index
}

// first is the index of the tab's first row that takes the selection, -1 when it has none.
func (t setTab) first() int { return dialog.StepOver(len(t.rows), 0, dialog.CmdTop, t.isHeader) }

// isHeader reports whether row i of the tab is a group title.
func (t setTab) isHeader(i int) bool { return i < len(t.rows) && t.rows[i].header }

// rowModified compares owned settings with their effective defaults.
func (s *session) rowModified(r setRow) bool {
	if r.spec != nil {
		return !r.spec.IsDefault(s.live.cfg)
	}

	if r.field != nil {
		return !r.field.IsDefault(s.live.pages.Read(r.page.File))
	}

	return false
}

// sidebarKey handles the sidebar focus toggle and the focused sidebar's keys; it reports whether it took the key.
func (s *session) sidebarKey(input string) bool {
	if keybinds.TogglesSidebar(input) {
		s.toggleSidebarFocus()

		return true
	}

	return s.sidebarFocused && s.sidebarFocusKey(input)
}

// toggleSidebarFocus turns the sidebar's focus mode on or off when the sidebar shows.
func (s *session) toggleSidebarFocus() {
	if !s.sidebarShown() {
		return
	}

	s.sidebarFocused = !s.sidebarFocused
	_ = s.paint() // a failed repaint is retried by the next one
}

// sidebarShown reports whether the layout draws the sidebar.
func (s *session) sidebarShown() bool {
	return !s.geometry(0).Compact
}

// sidebarFocusKey handles a key while the sidebar has focus.
func (s *session) sidebarFocusKey(input string) bool {
	key, ok := keys.Parse(input)
	if !ok {
		return false
	}

	if key.Release {
		return true
	}

	if key.Name == keys.Escape || (key.Plain() && key.Text == "q") {
		s.leaveSidebarFocus()

		return true
	}

	if !s.scrollSidebarKey(key) {
		s.leaveSidebarFocus()

		return false
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// sidebarScroll is what a key does to the focused sidebar.
type sidebarScroll int

const (
	sidebarUp sidebarScroll = iota + 1
	sidebarDown
	sidebarPageUp
	sidebarPageDown
	sidebarTop
	sidebarBottom
)

//nolint:gochecknoglobals // fixed key tables
var (
	sidebarNamedKeys = map[keys.Name]sidebarScroll{
		keys.Up: sidebarUp, keys.Down: sidebarDown, keys.PageUp: sidebarPageUp, keys.PageDown: sidebarPageDown,
		keys.Home: sidebarTop, keys.End: sidebarBottom,
	}
	sidebarTextKeys = map[string]sidebarScroll{
		"k": sidebarUp, "j": sidebarDown, " ": sidebarPageDown, "g": sidebarTop, "G": sidebarBottom,
	}
)

// scrollSidebarKey applies a scroll key to the sidebar and reports whether it was one.
func (s *session) scrollSidebarKey(key keys.Key) bool {
	action := sidebarNamedKeys[key.Name]
	if key.Plain() {
		action = sidebarTextKeys[key.Text]
	}

	now := time.Now()

	switch action {
	case sidebarUp:
		s.bar.Scroll(-1, now)
	case sidebarDown:
		s.bar.Scroll(1, now)
	case sidebarPageUp:
		s.bar.Page(-1, now)
	case sidebarPageDown:
		s.bar.Page(1, now)
	case sidebarTop:
		s.bar.Top(now)
	case sidebarBottom:
		s.bar.Bottom(now)
	default:
		return false
	}

	return true
}

// leaveSidebarFocus leaves the sidebar's focus mode and repaints to hide its scrollbar.
func (s *session) leaveSidebarFocus() {
	if !s.sidebarFocused {
		return
	}

	s.sidebarFocused = false
	_ = s.paint() // a failed repaint is retried by the next one
}

// blurSidebarOutside leaves sidebar focus on a press outside the sidebar.
func (s *session) blurSidebarOutside(p pane) {
	if p.id.kind != paneSidebar {
		s.leaveSidebarFocus()
	}
}

// terminalSize reads the controlling terminal's size; ok is false when it has none.
func terminalSize() (columns, rows int, ok bool) {
	columns, rows, err := term.GetSize(uintptr(syscall.Stdout))

	return columns, rows, err == nil && columns > 0 && rows > 0
}

func (s *session) watchResize() func() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGWINCH)

	done := make(chan struct{})

	go func() {
		for {
			select {
			case <-done:
				return
			case <-signals:
				s.mu.Lock()
				if s.refreshSize() {
					_ = s.paint() // a failed repaint is retried by the next one
				}
				s.mu.Unlock()
			}
		}
	}()

	return func() {
		signal.Stop(signals)
		close(done)
	}
}

// refreshSize reports whether the terminal changed size, and drops the painted rows when it did.
func (s *session) refreshSize() bool {
	columns, rows, ok := terminalSize()
	if !ok || (columns == s.columns && rows == s.rows) {
		return false
	}

	s.columns, s.rows = columns, rows
	s.painted = nil
	s.mouse.clearSelection()
	s.clearHover()

	return true
}

// Ranks of the picker's groups, in the order they show.
const (
	themeRankAutomatic = iota
	themeRankBuiltin
	themeRankScheme
)

// themeEntry is the index file's record of one theme; the extension writes it.
type themeEntry struct {
	Name   string   `json:"name"`
	Author string   `json:"author"`
	Dark   bool     `json:"dark"`
	Swatch []string `json:"swatch"` // "#rrggbb"
}

// themePath is the index file under the agent directory; "" when the directory is unknown.
func themePath(agentDir string) string {
	if agentDir == "" {
		return ""
	}

	return filepath.Join(agentDir, "pig-base24", "themes", "index.json")
}

// themeIndex reads the index file again only when its time or size changed. The zero value is ready.
type themeIndex struct {
	path    string
	modTime time.Time
	size    int64
	entries map[string]themeEntry
}

// Read returns the entries by theme id; none when the file is missing or broken.
func (i *themeIndex) Read(path string) map[string]themeEntry {
	info, err := os.Stat(path)
	if path == "" || err != nil {
		*i = themeIndex{path: path}

		return nil
	}

	if i.path == path && i.modTime.Equal(info.ModTime()) && i.size == info.Size() {
		return i.entries
	}

	var entries map[string]themeEntry

	data, err := os.ReadFile(path) //nolint:gosec // the extension's own file
	if err == nil {
		_ = json.Unmarshal(data, &entries) // malformed input keeps the zero value
	}

	*i = themeIndex{path: path, modTime: info.ModTime(), size: info.Size(), entries: entries}

	return entries
}

// themeArrange turns a selector of themes into the picker truffle shows: the extension's themes carry the scheme's
// name and author, and come after the other entries (automatic, dark, light), sorted by name.
func themeArrange(sel fe.Selector, entries map[string]themeEntry) fe.Selector {
	known := func(item fe.SelectorItem) bool {
		_, ok := entries[item.ID]

		return ok
	}

	if !slices.ContainsFunc(sel.Items, known) {
		return sel
	}

	items := slices.Clone(sel.Items)

	for n, item := range items {
		if entry, ok := entries[item.ID]; ok {
			items[n].Label = cmp.Or(entry.Name, item.Label)
			items[n].Detail = entry.Author
		}
	}

	rank := func(item fe.SelectorItem) int {
		switch _, ok := entries[item.ID]; {
		case ok:
			return themeRankScheme
		case strings.EqualFold(item.Label, "automatic"):
			return themeRankAutomatic
		default:
			return themeRankBuiltin
		}
	}

	slices.SortStableFunc(items, func(a, b fe.SelectorItem) int {
		if ra, rb := rank(a), rank(b); ra != rb {
			return cmp.Compare(ra, rb)
		}

		if rank(a) == themeRankScheme {
			return strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
		}

		return 0
	})

	sel.Items = items

	return sel
}

// showToast shows text as an info toast.
func (s *session) showToast(text string) {
	s.showLevelToast(text, fe.ToastInfo)
}

// showLevelToast puts text over the help row for toastLife with the badge of its level.
func (s *session) showLevelToast(text string, level fe.ToastLevel) {
	if s.mouse.toastTimer != nil {
		s.mouse.toastTimer.Stop()
	}

	s.mouse.toast = text
	s.mouse.toastLevel = level
	s.mouse.toastSeq++
	seq := s.mouse.toastSeq

	s.mouse.toastTimer = time.AfterFunc(s.live.cfg.ToastLife(), func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		if s.closed || s.mouse.toastSeq != seq {
			return
		}

		s.mouse.toast = ""
		_ = s.paint() // a failed repaint is retried by the next one
	})
}

// putToast draws the notice over the help row, as Crush's status bar does: a badge, then the message on a faint success
// fill.
func (s *session) putToast(grid [][]segment, geo layout.Geometry) {
	if s.mouse.toast == "" || geo.Status.H == 0 {
		return
	}

	row := geo.Status.Bottom() - 1
	if row < 0 || row >= len(grid) {
		return
	}

	level, soft := "info", style.SuccessMostSubtle

	switch s.mouse.toastLevel { //nolint:exhaustive // anything but warning or error is an info toast
	case fe.ToastWarning:
		level, soft = "warning", style.WarningSubtle
	case fe.ToastError:
		level, soft = "error", style.DestructiveSubtle
	default:
	}

	const toastPad = 2

	room := max(0, geo.Status.W-1)
	plain := states.Toast(s.palette, s.mouse.toast, level, max(0, room-toastPad))
	plain += strings.Repeat(" ", max(0, room-ansi.StringWidth(ansi.Strip(plain))))
	text := s.palette.Bg(soft, plain)
	grid[row] = cover(grid[row], geo.Status.X+1, text, s.columns)
}

// openTodo shows the To-Do overlay.
func (s *session) openTodo() {
	s.refreshLive()
	s.todos.Open()
	s.viewer = viewerTodo
	s.clearHover()
	s.mouse.clearSelection()
}

// todoInput handles a key while the To-Do overlay is open and reports whether it took it; its own key closes it again.
func (s *session) todoInput(input string) bool {
	closes, taken := keybinds.OpensTodo(input), true
	if !closes {
		closes, taken = s.todos.Key(input)
	}

	if !taken {
		return false
	}

	if closes {
		s.closeViewerAndOverlay()
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// todoView is the To-Do overlay. Tasks is the live file's list, set before each Render; the zero value is ready.
type todoView struct {
	dialog.Pane

	Tasks []sidebar.Task
}

// Open starts at the top of the list.
func (v *todoView) Open() { v.Rewind() }

// Render draws the overlay centred in area, as tall as the list needs.
func (v *todoView) Render(palette style.Palette, area dialog.Area) dialog.Block {
	width, height := dialog.Size(area)
	text := max(1, width-dialog.BorderCells-todoGutter*2-todoBarCells)

	lines := sidebar.TodoRows(palette, v.Tasks, text)
	if len(lines) == 0 {
		lines = []string{palette.Fg(style.FgSubtle, todoEmptyList)}
	}

	v.Fit(len(lines), height)
	v.Scroll(0)

	block := dialog.Render(palette, width, dialog.Frame{
		Title: "To-Do", Meta: v.progress(palette), Parts: v.Visible(palette, lines, text, todoGutter),
		Help: dialog.HelpLine(palette, todoHints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(block))

	return dialog.Block{Lines: block, X: x, Y: y}
}

// Key handles one key press and reports whether it closes the overlay; taken is false for what must reach PiG: terminal
// replies and ctrl+c.
func (v *todoView) Key(input string) (closes, taken bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return false, false
	}

	if k.Release {
		return false, true
	}

	cmd := dialog.Bind(k)
	if k.Plain() {
		if k.Text == "q" {
			return true, true
		}

		cmd = dialog.ReadingCommand(k.Text)
	}

	if cmd == dialog.CmdClose {
		return true, true
	}

	v.move(cmd)

	return false, true
}

// move scrolls the list for a move command.
func (v *todoView) move(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moves act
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

const (
	todoGutter    = 1 // the cell left of the rows
	todoBarCells  = 1 // the scrollbar column
	todoEmptyList = "No list yet: the agent writes one for work with several steps."
)

//nolint:gochecknoglobals // fixed todoHints
var todoHints = []dialog.Hint{dialog.HintScroll, dialog.HintClose}

// progress is "2 of 5 done" right of the title, empty without a list.
func (v *todoView) progress(palette style.Palette) string {
	done := 0

	for _, task := range v.Tasks {
		if task.Status == todoCompleted {
			done++
		}
	}

	if len(v.Tasks) == 0 {
		return ""
	}

	return " " + palette.Fg(style.FgMostSubtle, strconv.Itoa(done)+" of "+strconv.Itoa(len(v.Tasks))+" done")
}

// viewerKind is the full-screen viewer the session shows over the chat.
type viewerKind int

// The viewers, viewerNone while the chat shows.
const (
	viewerNone viewerKind = iota
	viewerSkill
	viewerKeys
	viewerContext
	viewerQuota
	viewerAgents
	viewerPruned
	viewerTodo
	viewerSessions
	viewerReport
)

// viewer is what the session needs of a full-screen viewer: its keys, how it scrolls, how it draws, and its clicks.
type viewer struct {
	Keys   func(input string) bool
	Scroll scroller
	Render func() dialog.Block
	Click  func(at mousePoint) bool
}

// scroller is how every viewer scrolls.
type scroller interface {
	Scroll(delta int)
	Page(pages int)
	Top()
	Bottom()
}

// viewerOf is the registry of viewers: the one place a new overlay is added. viewerNone has no entry.
func (s *session) viewerOf(kind viewerKind) (viewer, bool) {
	hot := s.hotIndex

	switch kind { //nolint:exhaustive // viewerNone, the default, has no viewer
	case viewerSkill:
		return viewer{Scroll: &s.skill, Render: func() dialog.Block {
			return s.skill.Render(s.palette, &s.md, s.theme, s.dialogArea())
		}}, true
	case viewerKeys:
		return viewer{Scroll: &s.keysView, Render: func() dialog.Block {
			return s.keysView.Render(s.palette, s.dialogArea())
		}}, true
	case viewerContext:
		return viewer{Keys: s.contextInput, Scroll: &s.ctx, Click: s.contextClick, Render: func() dialog.Block {
			s.syncContext()

			return s.ctx.Render(s.palette, s.dialogArea(), hot())
		}}, true
	case viewerQuota:
		return viewer{Keys: s.quotaInput, Scroll: &s.quota, Click: s.quotaClick, Render: func() dialog.Block {
			s.syncQuota()

			return s.quota.Render(s.palette, s.dialogArea(), hot())
		}}, true
	case viewerAgents:
		return viewer{Keys: s.agentsInput, Scroll: &s.agents, Click: s.agentsClick, Render: func() dialog.Block {
			s.syncAgents()

			return s.agents.Render(s.palette, s.dialogArea(), hot())
		}}, true
	case viewerPruned:
		return viewer{Keys: s.prunedInput, Scroll: &s.pruned, Click: s.prunedClick, Render: func() dialog.Block {
			s.syncPruned()

			return s.pruned.Render(s.palette, s.dialogArea(), hot())
		}}, true
	case viewerTodo:
		return viewer{Keys: s.todoInput, Scroll: &s.todos, Render: func() dialog.Block {
			s.todos.Tasks = s.live.state.Tasks

			return s.todos.Render(s.palette, s.dialogArea())
		}}, true
	case viewerSessions:
		return s.sessionsViewer(), true
	case viewerReport:
		return viewer{Keys: s.reportInput, Scroll: &s.reportView, Render: func() dialog.Block {
			s.syncReport()

			return s.reportView.Render(s.palette, s.dialogArea())
		}}, true
	default:
		return viewer{}, false
	}
}

// takesClicks reports whether the open viewer's rows take clicks: a click outside it closes it, a click inside goes to
// it.
func (s *session) takesClicks() bool {
	v, ok := s.viewerOf(s.viewer)

	return ok && v.Click != nil
}

// openSkill reads the skill's SKILL.md and shows it in the viewer; it reports whether the screen changed.
func (s *session) openSkill(skill sidebar.Skill) {
	src, err := skills.Read(skill.Path)
	if err != nil {
		s.showLevelToast(fmt.Sprintf("Cannot open skill %s: %v", skill.Name, err), fe.ToastError)

		return
	}

	fields, body := skills.Parse(src)
	s.skill.Open(skill.Name, fields, body)
	s.viewer = viewerSkill
	s.clearHover()
	s.mouse.clearSelection()
}

// openKeybinds shows the keybinds overlay.
func (s *session) openKeybinds() {
	s.keysView.Open()
	s.viewer = viewerKeys
	s.clearHover()
	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one
}

// closeViewer hides the open viewer, whichever it is, and reports whether one was open.
func (s *session) closeViewer() bool {
	was := s.viewerOpen()
	s.viewer = viewerNone
	s.clearHover()
	s.mouse.clearSelection()

	return was
}

// viewerInput handles a key while a viewer is open and reports whether it took it.
func (s *session) viewerInput(input string) bool {
	if v, ok := s.viewerOf(s.viewer); ok && v.Keys != nil {
		return v.Keys(input)
	}

	key, taken := skills.KeyOf(input)
	if taken {
		s.skillKey(key)
	}

	return taken
}

// skillKey acts on a key while the viewer is open.
func (s *session) skillKey(key skills.Key) {
	switch key { //nolint:exhaustive // KeyNone does nothing
	case skills.KeyClose:
		s.closeViewer()
	case skills.KeyUp:
		s.scroller().Scroll(-1)
	case skills.KeyDown:
		s.scroller().Scroll(1)
	case skills.KeyPageUp:
		s.scroller().Page(-1)
	case skills.KeyPageDown:
		s.scroller().Page(1)
	case skills.KeyTop:
		s.scroller().Top()
	case skills.KeyBottom:
		s.scroller().Bottom()
	default:
		return
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one
}

// scroller is the open viewer, which scrolls the same way whichever it is; the skill viewer while none is open.
func (s *session) scroller() scroller {
	if v, ok := s.viewerOf(s.viewer); ok {
		return v.Scroll
	}

	return &s.skill
}

// putViewer draws the open full-size viewer over the grid, and reports whether there was one.
func (s *session) putViewer(grid [][]segment) bool {
	v, ok := s.viewerOf(s.viewer)
	if !ok {
		return false
	}

	s.putBlocks(grid, []dialog.Block{v.Render()})

	return true
}

// viewerClick closes the open viewer on a click outside it, and passes a click inside to it.
func (s *session) viewerClick(p pane, at mousePoint) bool {
	if p.id.kind != paneModal {
		return s.closeViewerAndOverlay()
	}

	if v, ok := s.viewerOf(s.viewer); ok && v.Click != nil {
		return v.Click(at)
	}

	return false
}

// viewerOpen reports whether a viewer shows over the chat.
func (s *session) viewerOpen() bool {
	return s.viewer != viewerNone
}

// wheelTurn gathers a wheel notch at a cell; the first notch of a window schedules flushWheel, so a fast wheel scrolls
// once per window instead of once per report.
func (s *session) wheelTurn(delta int, at mousePoint) {
	if delta == 0 {
		return
	}

	s.mouse.wheelAt = at

	if s.mouse.wheel.Add(delta) {
		time.AfterFunc(wheelWindow, s.flushWheel)
	}
}

// flushWheel applies the turns gathered in the last window to the pane the pointer was over.
func (s *session) flushWheel() {
	s.mu.Lock()
	defer s.mu.Unlock()

	delta := s.mouse.wheel.Take()
	if s.closed || delta == 0 {
		return
	}

	p, ok := s.paneAt(s.mouse.wheelAt)
	if !ok {
		p, ok = s.modalPane() // a dialog takes the wheel wherever the pointer is
	}

	if !ok {
		return
	}

	switch p.id.kind {
	case paneChat:
		s.chat.Scroll(delta * wheelLines)
	case paneSidebar:
		s.mouse.clearSelection()
		s.bar.Scroll(delta*wheelLines, time.Now())
	case paneModal:
		s.modalWheel(p, delta)
	case paneEditor:
		return
	default:
	}

	_ = s.paint() // a failed repaint is retried by the next one
}

// modalWheel scrolls the dialog under the pointer by delta notches.
func (s *session) modalWheel(p pane, delta int) {
	if s.choose.open {
		for range max(delta, -delta) * wheelLines {
			s.chooserMove(chooserWheelCommand(delta), len(s.entries()))
		}

		return
	}

	if s.overlayWheel(p, delta) {
		return
	}

	if s.viewerOpen() {
		s.mouse.clearSelection()
		s.scroller().Scroll(delta * wheelLines)

		return
	}

	s.moveHighlight(p.id.index, delta*wheelLines)
}

// overlayWheel hands a wheel turn to the extension overlay under the pointer, or the topmost one when the pointer is
// elsewhere; it reports whether an overlay took it.
func (s *session) overlayWheel(p pane, delta int) bool {
	if p.id.index >= len(s.mouse.blocks) || s.mouse.blocks[p.id.index].Node == "" || s.env.Wheel == nil {
		return false
	}

	row := min(max(s.mouse.wheelAt.Row, p.text.Y), p.text.Y+max(p.text.H-1, 0)) - p.text.Y
	column := min(max(s.mouse.wheelAt.Col, p.text.X), p.text.X+max(p.text.W-1, 0)) - p.text.X

	s.env.Wheel(fe.Wheel{Node: s.mouse.blocks[p.id.index].Node, Row: row, Column: column, Delta: delta})

	return true
}

// moveHighlight steps a dialog's highlighted row by delta, as the arrow keys would.
func (s *session) moveHighlight(index, delta int) {
	list := s.mouse.blocks[index].List
	if list != nil && list.Node == "" {
		s.settingsWheel(delta)

		return
	}

	if list == nil || len(list.Items) == 0 || s.env.Act == nil {
		return
	}

	target := min(max(max(list.Selected, 0)+delta, 0), len(list.Items)-1)
	if target == list.Selected {
		return
	}

	list.Selected = target
	s.act(fe.Action{Node: list.Node, Kind: fe.Highlight, Item: list.Items[target]})
}
