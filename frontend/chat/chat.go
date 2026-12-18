// Package chat paints the transcript: a top-anchored list of messages, thinking boxes and tool cards.
package chat

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/editor"
	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/skills"
	"github.com/8-six/truffle/frontend/states"
	"github.com/8-six/truffle/frontend/style"
	"github.com/8-six/truffle/frontend/truncate"
)

// entry is one node of the transcript with its rendering at the width it was last drawn at.
type entry struct {
	id    string
	node  fe.Node
	width int
	lines []string
	// clicks are the rows of lines that toggle the entry when clicked.
	clicks []int
}

// Chat is the transcript list. The zero value is ready; it is not safe for concurrent use, so the session's lock guards
// it.
type Chat struct {
	bodyBg                 style.Token // the mixed look's card body background, by the card's status
	welcoming              bool        // the last render drew the welcome, nothing else
	work                   liveWork    // the mixed look's background work, for the cards that started it
	entries                []entry
	expanded               map[string]bool
	startupOver            bool            // FinishStartup ran; notices mounted from now on draw
	banners                map[string]bool // ids of the notices mounted during startup, which stay hidden
	palette                style.Palette
	theme                  *fe.Theme
	md                     style.Markdown
	footer                 fe.Footer
	working                string // the indicator row under the last message while PiG works, "" when idle
	waitingFor             string // the tool whose running call waits on the user's answer, "" when none does
	view                   viewport
	hover                  string // id of the entry under the pointer
	toolRows, thinkingRows int    // rows a card and a thinking box show collapsed; 0 is the default
	look                   Look
	levels                 map[string]int // compact tool cards the user stepped, by entry id
	spinner                string         // glyph of a running tool call

	total, height int      // size of the last render, which scrolling needs
	top           int      // first row drawn by the last render
	targets       []string // per row of the whole list: the entry a click there toggles, or ""
}

// FinishStartup closes the startup banner: the notices mounted so far stay hidden, while notices mounted later, such as
// PiG's command output, warnings and errors, draw even before the first message.
func (c *Chat) FinishStartup() {
	if c.startupOver {
		return
	}

	if c.banners == nil {
		c.banners = map[string]bool{}
	}

	for _, e := range c.entries {
		if isNotice(e.node) {
			c.banners[e.id] = true
		}
	}

	c.startupOver = true
}

// Apply applies one transcript op.
func (c *Chat) Apply(op fe.Op) {
	at := slices.IndexFunc(c.entries, func(e entry) bool { return e.id == op.ID })

	switch op.Kind {
	case fe.Remove:
		if at >= 0 {
			c.entries = slices.Delete(c.entries, at, at+1)
		}

		delete(c.expanded, op.ID)
	case fe.Update:
		if at >= 0 {
			c.entries[at] = entry{id: op.ID, node: op.Node}

			return
		}

		fallthrough
	case fe.Insert:
		if at >= 0 {
			c.entries = slices.Delete(c.entries, at, at+1)
		}

		index := min(max(op.Index, 0), len(c.entries))
		c.entries = slices.Insert(c.entries, index, entry{id: op.ID, node: op.Node})
	default:
	}
}

// SetTheme switches colours; renderings made in other colours are dropped.
func (c *Chat) SetTheme(theme *fe.Theme) {
	palette := style.Resolve(theme)
	if maps.Equal(palette, c.palette) {
		return
	}

	c.palette, c.theme = palette, theme
	c.dropRenderings()
}

// SetLimits sets how many rows a tool card and a thinking box show before they collapse; renderings made with other
// limits are dropped. Zero is the default of ten.
func (c *Chat) SetLimits(tool, thinking int) {
	if tool == c.toolRows && thinking == c.thinkingRows {
		return
	}

	c.toolRows, c.thinkingRows = tool, thinking
	c.dropRenderings()
}

// SetLook sets whether pasted image paths show as chips and whether tool cards keep their full look; renderings made
// with other values are dropped.
func (c *Chat) SetLook(look Look) {
	if look == c.look {
		return
	}

	c.look = look
	c.dropRenderings()
}

// Look is the part of the transcript's look the settings choose.
type Look struct {
	ImageBlocks bool // a pasted image's path shows as a chip
	Full        bool // tool cards keep their full look instead of the compact header
}

func limit(set int) int {
	if set <= 0 {
		return collapsedLines
	}

	return set
}

// SetFooter gives the turn footer its model and provider.
func (c *Chat) SetFooter(footer fe.Footer) {
	c.footer = footer
}

// Footer returns the Footer node, if PiG mounted it in the transcript.
func (c *Chat) Footer() (fe.Footer, bool) {
	for _, e := range c.entries {
		if f, ok := e.node.(fe.Footer); ok {
			return f, true
		}
	}

	return fe.Footer{}, false
}

// SetWorking sets the indicator row drawn under the last message; "" removes it.
func (c *Chat) SetWorking(row string) { c.working = row }

// SetWaiting names the tool whose running call waits on the user's answer to a permission prompt, "" for none; its
// card says so instead of spinning.
func (c *Chat) SetWaiting(tool string) {
	if tool == c.waitingFor {
		return
	}

	c.waitingFor = tool

	for i := range c.entries {
		if card, ok := c.entries[i].node.(fe.ToolCard); ok && running(card) {
			c.entries[i].lines = nil
		}
	}
}

// SetSpinner sets the glyph of running tool calls; cards that show it are drawn again when it changes.
func (c *Chat) SetSpinner(glyph string) {
	if glyph == c.spinner {
		return
	}

	c.spinner = glyph

	for i := range c.entries {
		card, ok := c.entries[i].node.(fe.ToolCard)
		running := ok && (card.Status == fe.ToolPending || card.Status == fe.ToolRunning)

		if ok && (running && (c.isCompact(card) || style.Mix) || c.backgroundStatus(card) == statusRunning) {
			c.entries[i].lines = nil
		}
	}
}

// Started reports whether the transcript holds anything that draws: a message, a card, or a line PiG added after
// startup. A blank line does not start the chat; PiG mounts one as a spacer before the first message.
func (c *Chat) Started() bool {
	return slices.ContainsFunc(c.entries, func(e entry) bool {
		switch n := e.node.(type) {
		case fe.Lines:
			return c.startupOver && !c.banners[e.id] && !blankLines(n)
		case fe.Toast:
			return false
		default:
			return true
		}
	})
}

// hidden reports whether e stays out of the list: PiG's startup lines (before FinishStartup and the ones recorded
// then), blank lines before anything has drawn, and toasts until the transcript has something else drawing.
func (c *Chat) hidden(e entry, drawing bool) bool {
	if style.Mix && toggleNotice(e.node) { // the change itself shows; the notice would only push the chat up
		return true
	}

	switch n := e.node.(type) {
	case fe.Lines:
		return !c.startupOver || c.banners[e.id] || (blankLines(n) && !drawing)
	case fe.Toast:
		return !c.Started() || c.banners[e.id]
	default:
		return false
	}
}

// spacesNotice reports whether the entry at i is the blank row PiG mounts above a toggle notice, which goes with it.
func (c *Chat) spacesNotice(i int) bool {
	n, ok := c.entries[i].node.(fe.Lines)

	return ok && style.Mix && blankLines(n) && i+1 < len(c.entries) && toggleNotice(c.entries[i+1].node)
}

// toggleNotices are PiG's notices after a key that shows or hides part of every card, "Tool output: expanded".
var toggleNotices = regexp.MustCompile(`^(Tool output|Thinking blocks): \S+$`)

// toggleNotice reports whether node is one of toggleNotices.
func toggleNotice(node fe.Node) bool {
	switch n := node.(type) {
	case fe.Lines:
		return ToggleNoticeRow(strings.Join(n.Lines, " "))
	case fe.Toast:
		return ToggleNoticeRow(n.Text) || ToggleNoticeRow(strings.Join(n.Lines, " "))
	default:
		return false
	}
}

// ToggleNoticeRow reports whether a row of the dock is one of toggleNotices, which PiG shows as its status line.
func ToggleNoticeRow(row string) bool {
	return toggleNotices.MatchString(strings.TrimSpace(ansi.Strip(row)))
}

// blankLines reports whether a notice draws nothing but blank rows; PiG mounts one as a spacer before a message.
func blankLines(n fe.Lines) bool {
	for _, line := range n.Lines {
		if strings.TrimSpace(ansi.Strip(line)) != "" {
			return false
		}
	}

	return true
}

type argumentNode struct {
	key      string
	value    string
	children []argumentNode
	more     int
}

// argumentRows draws arguments independently of the tool's output card.
func argumentRows(tool string, args map[string]any, width int, fg painter) []string {
	nodes := argumentChildren(reflect.ValueOf(args), tool, 0)

	var (
		rows []string
		draw func([]argumentNode, string)
	)

	draw = func(nodes []argumentNode, indent string) {
		for i, node := range nodes {
			last := i == len(nodes)-1

			branch, next := style.TreeBranch, style.TreeRail
			if last {
				branch, next = style.TreeEnd, "   "
			}

			prefix := indent + branch

			row := fg(style.FgMoreSubtle, prefix+node.key)
			if node.value != "" {
				row += fg(style.FgMoreSubtle, ": ") + fg(style.FgBase, node.value)
			}

			rows = append(rows, ansi.Truncate(row, max(0, width), style.Ellipsis))

			if node.more > 0 {
				note := indent + next + fmt.Sprintf(style.Ellipsis+" (%d more lines)", node.more)
				rows = append(rows, fg(style.FgMoreSubtle, ansi.Truncate(note, max(0, width), style.Ellipsis)))
			}

			draw(node.children, indent+next)
		}
	}
	draw(nodes, "")

	return rows
}

// The depth bound also keeps cyclic or unexpectedly deep SDK values from blocking rendering.
const argumentDepth = 64

func argumentChildren(value reflect.Value, tool string, depth int) []argumentNode {
	if depth >= argumentDepth {
		return []argumentNode{{key: style.Ellipsis}}
	}

	value = argumentIndirect(value)
	if !value.IsValid() {
		return nil
	}

	var nodes []argumentNode

	switch value.Kind() { //nolint:exhaustive // All other kinds are scalars or have no children.
	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String {
			return nil
		}

		keys := value.MapKeys()
		slices.SortFunc(keys, func(a, b reflect.Value) int {
			return argumentKeyCompare(tool, a.String(), b.String())
		})

		for _, key := range keys {
			if node, ok := argumentValue(key.String(), value.MapIndex(key), tool, depth+1); ok {
				nodes = append(nodes, node)
			}
		}
	case reflect.Array, reflect.Slice:
		return argumentItems(value, tool, depth)
	default:
	}

	return nodes
}

func argumentItems(value reflect.Value, tool string, depth int) []argumentNode {
	var nodes []argumentNode

	for i := range value.Len() {
		if node, ok := argumentValue(strconv.Itoa(i+1), value.Index(i), tool, depth+1); ok {
			nodes = append(nodes, node)
		}
	}

	return nodes
}

func argumentValue(key string, value reflect.Value, tool string, depth int) (argumentNode, bool) {
	value = argumentIndirect(value)
	if !value.IsValid() {
		return argumentNode{}, false
	}

	node := argumentNode{key: key}

	switch value.Kind() { //nolint:exhaustive // All other kinds are scalars or have no children.
	case reflect.Map, reflect.Slice, reflect.Array:
		node.children = argumentChildren(value, tool, depth)

		return node, len(node.children) > 0
	case reflect.String:
		text := strings.ReplaceAll(value.String(), "\r\n", "\n")
		if text == "" {
			return argumentNode{}, false
		}

		lines := strings.Split(text, "\n")
		node.value = strings.ReplaceAll(lines[0], "\t", "    ")
		node.more = len(lines) - 1
	default:
		if !value.CanInterface() {
			return argumentNode{}, false
		}

		node.value = fmt.Sprint(value.Interface())
	}

	return node, true
}

func argumentIndirect(value reflect.Value) reflect.Value {
	for i := 0; value.IsValid() && (value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer); i++ {
		if i >= argumentDepth || value.IsNil() {
			return reflect.Value{}
		}

		value = value.Elem()
	}

	return value
}

func argumentKeyCompare(tool, a, b string) int {
	var order []string

	switch tool {
	case toolAsk:
		order = []string{"questions", "header", "question", "options", "label", "description", "preview"}
	case toolTodo:
		order = []string{"todos", "content", "activeForm", "status"}
	case toolAgent, toolLegacyAgent, "crush_agent_status", "crush_agent_steer", "crush_agent_stop":
		order = []string{"action", "mode", "id"}
	default:
		order = mainArguments
	}

	ai, bi := slices.Index(order, a), slices.Index(order, b)
	if ai < 0 {
		ai = len(order)
	}

	if bi < 0 {
		bi = len(order)
	}

	if ai != bi {
		return ai - bi
	}

	return strings.Compare(a, b)
}

// The role labels of the message blocks; a tool block's label is the tool's name.
const (
	labelUser      = "User"
	labelAssistant = "Assistant"
)

// painter paints text in a token: the palette's Fg, or its hover shift.
type painter func(style.Token, string) string

// blockHeader is how every block starts, whatever its role: an icon, the role label in its token, and a space for the
// caller's detail. The body of the block starts under the label.
func blockHeader(icon, label string, token style.Token, fg painter) string {
	return icon + " " + fg(token, label) + " "
}

// block is a header row over body rows, each behind rail.
func block(header string, body []string, rail string) []string {
	out := make([]string, 0, 1+len(body))
	out = append(out, header)

	return append(out, prefixed(body, rail)...)
}

// box fills a row to width on the faint background, in the foreground token.
func (c *Chat) box(foreground style.Token, line string, width int) string {
	painted := c.palette.Fg(foreground, line)
	filler := strings.Repeat(" ", max(0, width-ansi.StringWidth(line)))

	bg := style.Surface
	if style.Mix && c.bodyBg != "" {
		bg = c.bodyBg
	}

	return c.palette.Bg(bg, painted+filler)
}

// Levels of a compact tool card: the header alone, the body cut to the row limit, the whole body.
const (
	levelHeader = iota
	levelCut
	levelFull
)

// isCompact reports whether a card draws as a one-line header.
func (c *Chat) isCompact(card fe.ToolCard) bool {
	return !c.look.Full && compactTools[card.Name]
}

// level is how much of a compact card shows: errors start cut open, a click steps to the next level.
func (c *Chat) level(id string, card fe.ToolCard) int {
	if card.Expanded {
		return levelFull
	}

	if level, ok := c.levels[id]; ok {
		return level
	}

	if card.Status == fe.ToolError {
		return levelCut
	}

	return levelHeader
}

// nextLevel is the level a click on a compact card leads to; the full level is skipped when the cut hides nothing.
func (c *Chat) nextLevel(id string, card fe.ToolCard) int {
	switch c.level(id, card) {
	case levelHeader:
		return levelCut
	case levelCut:
		if _, hidden := collapse(toolBody(card), limit(c.toolRows)); hidden > 0 {
			return levelFull
		}

		return levelHeader
	default:
		return levelHeader
	}
}

// toggleCompact steps a compact tool card to its next level and reports whether id was one.
func (c *Chat) toggleCompact(id string) bool {
	for i := range c.entries {
		card, ok := c.entries[i].node.(fe.ToolCard)
		if c.entries[i].id != id || !ok || !c.isCompact(card) {
			continue
		}

		if c.levels == nil {
			c.levels = map[string]int{}
		}

		c.levels[id] = c.nextLevel(id, card)
		c.entries[i].lines = nil

		return true
	}

	return false
}

// hintRows is the rows a body adds besides its lines: the gap above it and the hint under it.
const hintRows = 2

// compactLines draws a compact card: the header, and below it the body at the card's level, behind the status bar.
func (c *Chat) compactLines(id string, card fe.ToolCard, width int) []string {
	inner := max(1, width-messagePad)
	header := make([]string, 1, 1+len(toolBody(card))+hintRows)
	header[0] = c.compactHeader(id, card, inner)

	body := toolBody(card)
	level := c.level(id, card)

	if len(body) == 0 || level == levelHeader {
		return c.railed(card, header, width)
	}

	if level == levelCut {
		if kept, hidden := collapse(body, limit(c.toolRows)); hidden > 0 {
			body = append(slices.Clone(kept), hintMark+hiddenHint(hidden))
		}
	}

	number := level == levelFull && card.Name == toolRead

	return c.railed(card, append(header, c.bodyRowsNumbered(id, body, inner, number)...), width)
}

// railed puts a card's rows behind its status bar, or, in the Pi look, on a block in its status background.
func (c *Chat) railed(card fe.ToolCard, lines []string, width int) []string {
	if !style.Pi {
		return prefixed(lines, c.toolBar(card)+" ")
	}

	bg := style.BgLessVisible

	// A status maps to a few of the colours.
	//exhaustive:ignore
	switch style.Status(toolStatus(card)).Token {
	case style.Success:
		bg = style.SuccessMostSubtle
	case style.Error:
		bg = style.DestructiveSubtle
	default:
	}

	return c.palette.Block(bg, lines, width)
}

// statusBg is Pi's background for a tool result in the card's status: green when it worked, red when it failed.
func statusBg(card fe.ToolCard) style.Token {
	// A status maps to a few of the colours.
	//exhaustive:ignore
	switch style.Status(toolStatus(card)).Token {
	case style.Success:
		return style.SuccessMostSubtle
	case style.Error:
		return style.DestructiveSubtle
	default:
		return style.BgLessVisible
	}
}

// toolBar is the left transcript bar of a tool card in its status colour.
func (c *Chat) toolBar(card fe.ToolCard) string {
	return c.palette.Fg(style.Status(toolStatus(card)).Token, style.BorderThin)
}

func (c *Chat) bodyRowsNumbered(id string, body []string, inner int, number bool) []string {
	fg := c.fgFor(id)
	blockWidth := max(1, inner-messagePad)
	pad := strings.Repeat(" ", messagePad)
	rows := make([]string, 1, len(body)+1)
	rows[0] = ""

	for _, line := range c.wrapBody(body, blockWidth, fg, number) {
		rows = append(rows, pad+line)
	}

	return rows
}

// compactHeader is `✓ View main.go:1-80 · 80 lines`, with a diff stat after an edit's file.
func (c *Chat) compactHeader(id string, card fe.ToolCard, width int) string {
	fg := c.fgFor(id)
	sum := summarize(card)

	icon := c.toolIcon(card)
	if c.spinner != "" && (card.Status == fe.ToolPending || card.Status == fe.ToolRunning) {
		icon = c.spinner
	}

	head := blockHeader(icon, toolTitle(card.Name), style.Info, fg)
	room := max(0, width-ansi.StringWidth(ansi.Strip(head)))

	tail := c.diffTail(sum, fg)
	if sum.detail != "" {
		tail += fg(style.FgMoreSubtle, " "+style.DetailSeparator+" "+sum.detail)
	}

	tailWidth := ansi.StringWidth(ansi.Strip(tail))
	target := ansi.Truncate(sum.target, max(0, room-tailWidth), style.Ellipsis)

	return head + fg(style.FgSubtle, target) + tail
}

// diffTail is ` +12 −3`, the added count green and the removed count red; empty for a call with no change.
func (c *Chat) diffTail(sum summary, fg painter) string {
	var out strings.Builder

	if sum.added > 0 {
		// Writes to a [strings.Builder] cannot fail.
		_, _ = out.WriteString(" " + fg(style.Success, "+"+strconv.Itoa(sum.added)))
	}

	if sum.gone > 0 {
		_, _ = out.WriteString(" " + fg(style.Error, style.Minus+strconv.Itoa(sum.gone)))
	}

	return out.String()
}

var imageToken = regexp.MustCompile(regexp.QuoteMeta(style.ImageIcon) + `\x{a0}image\x{a0}#\d+`)

// chipText swaps the pasted image paths of a user message for tokens the renderer keeps whole.
func (c *Chat) chipText(text string) string {
	if !c.look.ImageBlocks {
		return text
	}

	return editor.ReplaceBlocks(text, editor.Block.Token)
}

// chipLines paints the tokens left in rendered lines as image chips, drawn like the composer's.
func (c *Chat) chipLines(lines []string) []string {
	if !c.look.ImageBlocks {
		return lines
	}

	out := make([]string, len(lines))

	for i, line := range lines {
		out[i] = imageToken.ReplaceAllStringFunc(line, func(token string) string {
			chip := " " + strings.ReplaceAll(token, " ", " ") + " "

			return c.palette.Bg(style.Chip, c.palette.Fg(style.OnPrimary, chip))
		})
	}

	return out
}

// Key is a chat scroll key.
type Key int

// Chat scroll keys.
const (
	KeyPageUp Key = iota + 1
	KeyPageDown
	KeyTop    // ctrl+home
	KeyBottom // ctrl+end
)

const (
	kittyKeypadPageUp   = 57421 // CSI u code of the keypad PageUp, which kitty sends for it in its enhanced mode
	kittyKeypadPageDown = 57422
	kittyKeypadHome     = 57423
	kittyKeypadEnd      = 57424

	modCtrl   = 4 // bit of the modifier field, which is the bitmask plus one
	modAlt    = 2
	evRelease = "3"
)

// DecodeKey reads one chat scroll key from raw input: the legacy `CSI 5 ~` forms and the kitty keyboard protocol ones,
// with a modifier field and an event type (`CSI 5;1:1 ~`, `CSI 57421;1:3 u`).
func DecodeKey(input string) (key Key, ok bool) {
	rest, found := strings.CutPrefix(input, "\x1b[")
	if !found || rest == "" {
		return 0, false
	}

	final := rest[len(rest)-1]
	body := rest[:len(rest)-1]
	keys, mods, _ := strings.Cut(body, ";")
	code, _, _ := strings.Cut(keys, ":")
	mod, event, _ := strings.Cut(mods, ":")

	key = decodeCode(final, code)
	if key == 0 {
		return 0, false
	}

	if event == evRelease {
		return 0, true
	}

	if key == KeyTop || key == KeyBottom {
		bits, err := strconv.Atoi(mod)
		if err != nil || (bits-1)&modCtrl == 0 || (bits-1)&modAlt != 0 {
			return 0, false
		}
	}

	return key, true
}

//nolint:gochecknoglobals // the key tables
var (
	// tildeKeys are the `CSI n ~` codes; 1 and 4 are the xterm names of Home and End, 7 and 8 the rxvt ones.
	tildeKeys = map[string]Key{"5": KeyPageUp, "6": KeyPageDown, "1": KeyTop, "7": KeyTop, "4": KeyBottom, "8": KeyBottom}
	// uKeys are the CSI u codes of the keypad keys.
	uKeys = map[string]Key{
		strconv.Itoa(kittyKeypadPageUp): KeyPageUp, strconv.Itoa(kittyKeypadPageDown): KeyPageDown,
		strconv.Itoa(kittyKeypadHome): KeyTop, strconv.Itoa(kittyKeypadEnd): KeyBottom,
	}
)

func decodeCode(final byte, code string) Key {
	switch {
	case final == '~':
		return tildeKeys[code]
	case final == 'u':
		return uKeys[code]
	case final == 'H' && (code == "" || code == "1"):
		return KeyTop
	case final == 'F' && (code == "" || code == "1"):
		return KeyBottom
	default:
		return 0
	}
}

// HandleKey scrolls on PageUp and PageDown and reports whether it took the key; a release of one is taken and ignored.
func (c *Chat) HandleKey(input string) bool {
	key, ok := DecodeKey(input)
	if !ok || key == KeyTop || key == KeyBottom {
		return false
	}

	c.Press(key)

	return true
}

// Press scrolls for a decoded key: a page, or all the way to the top or the bottom.
func (c *Chat) Press(key Key) {
	page := max(1, c.height-1)

	switch key {
	case KeyPageUp:
		c.Scroll(-page)
	case KeyPageDown:
		c.Scroll(page)
	case KeyTop:
		c.Scroll(-c.total)
	case KeyBottom:
		c.Scroll(c.total)
	default:
	}
}

const (
	messagePad = 2   // Crush's MessageLeftPaddingTotal
	maxText    = 120 // widest message text, for readability
)

// textWidth is the width messages wrap at inside a list of the given width.
func textWidth(width int) int {
	return max(1, min(width-messagePad, maxText))
}

// drawText draws a message on its own, outside a turn: an assistant message always takes its header.
func (c *Chat) drawText(text fe.MarkdownText, width int) []string {
	return c.turnText(text, width, c.assistantHeader())
}

func (c *Chat) markdown(width int, src string) []string {
	out, err := c.md.Render(c.theme, width, src)
	if err != nil {
		return strings.Split(ansi.Wrap(src, width, ""), "\n")
	}

	return strings.Split(out, "\n")
}

// userLines draws the message as a block: a `│ User` header, then the text behind the same Accent `│`.
func (c *Chat) userLines(text string, width int) []string {
	if style.Pi {
		body := c.markdown(max(1, textWidth(width)), strings.TrimSpace(c.chipText(text)))

		return c.palette.Block(style.UserBg, c.chipLines(body), width)
	}

	bar := c.palette.Fg(style.Accent, style.BorderThin)
	header := bar + " " + c.palette.Bold(style.Accent, labelUser)

	if style.Mix {
		return c.mixUser(text, width)
	}

	body := c.markdown(max(1, textWidth(width)-messagePad), strings.TrimSpace(c.chipText(text)))

	return block(header, c.chipLines(body), bar+" ")
}

// assistantBar is the left bar of an assistant block.
func (c *Chat) assistantBar() string { return c.palette.Fg(style.TextMuted, style.BorderThin) }

// assistantHeader is the `│ Assistant` header row of an assistant block.
func (c *Chat) assistantHeader() string {
	if style.Pi {
		return ""
	}

	if style.Mix { // the Surface panel tells the reply apart; it needs no label
		return ""
	}

	return c.assistantBar() + " " + c.palette.Fg(style.TextMuted, labelAssistant)
}

// assistantBody is the text of an assistant block, under the label of its header.
func (c *Chat) assistantBody(text string, width int) []string {
	if style.Pi {
		return prefixed(c.markdown(max(1, textWidth(width)), text), " ")
	}

	if style.Mix {
		return c.mixAssistant(text, width)
	}

	return prefixed(c.markdown(max(1, textWidth(width)-messagePad), text), c.assistantBar()+" ")
}

func (c *Chat) errorLines(lines []string, width int) []string {
	if len(lines) == 0 {
		return nil
	}

	return states.Error(c.palette, "Error", strings.Join(lines, "\n"), max(1, textWidth(width)))
}

// extensionErrorPrefix is the start of PiG's themed notice for an extension handler error.
var extensionErrorPrefix = regexp.MustCompile(`^Extension "[^"]+" error: (.+)$`)

// noticeLines draws PiG's own lines: an extension error becomes the shared error block with its path shortened, a
// skill invocation whose source reaches us is Markdown, collapsed like a tool body, and anything else is n.Lines.
func (c *Chat) noticeLines(n fe.Lines, width int) []string {
	if message, ok := extensionErrorMessage(n.Lines); ok {
		inner := max(1, textWidth(width))

		return states.Error(c.palette, "Error", shortenErrorPath(message, max(1, inner-errorPad)), inner)
	}

	name, content, ok := skills.Source(n)
	if !ok {
		return n.Lines
	}

	lines := skills.Lines(c.palette, &c.md, c.theme, width, name, content)
	if n.View.Root.Expanded {
		return lines
	}

	kept, hidden := collapse(lines, limit(c.toolRows))
	if hidden > 0 {
		kept = append(kept, "  "+c.palette.Fg(style.FgMostSubtle, hiddenHint(hidden)))
	}

	return kept
}

// extensionErrorMessage joins PiG's wrapped extension error notice lines and returns the message without its prefix.
func extensionErrorMessage(lines []string) (string, bool) {
	parts := make([]string, 0, len(lines))

	for _, line := range lines {
		if text := strings.TrimSpace(ansi.Strip(line)); text != "" {
			parts = append(parts, text)
		}
	}

	match := extensionErrorPrefix.FindStringSubmatch(strings.Join(parts, " "))
	if match == nil {
		return "", false
	}

	return match[1], true
}

// shortenErrorPath middle-truncates a leading path in an error message so path and detail fit in width cells.
func shortenErrorPath(message string, width int) string {
	path, rest, ok := strings.Cut(message, ": ")
	if !ok || !strings.ContainsAny(path, `/\`) {
		return message
	}

	room := max(minErrorPath, width-ansi.StringWidth(rest)-errorPathGap)

	return truncate.Path(path, room) + ": " + rest
}

func prefixed(lines []string, prefix string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = prefix + line
	}

	return out
}

// Render draws the visible rows of a list width cells wide in height rows, plus a scrollbar cell when the list
// overflows. The list starts at the top and follows the bottom until the user scrolls up.
func (c *Chat) Render(width, height int) []string {
	if width <= 0 || height <= 0 {
		return nil
	}

	all, targets := c.rows(width)

	c.total, c.height, c.targets = len(all), height, targets

	top := c.view.top(c.total, height)
	c.top = top
	visible := all[top:min(len(all), top+height)]

	if c.total <= height {
		if style.Mix && c.welcoming { // the welcome sits on the composer, one blank row above it
			pad := make([]string, max(0, height-len(visible)-1), height)

			return append(pad, visible...)
		}

		return visible
	}

	return c.withScrollbar(visible, width, top)
}

// rows is every row of the list, one blank row between items, and the entry each row toggles.
//
//nolint:cyclop,gocognit // one walk builds the visible rows and their click targets
func (c *Chat) rows(width int) (rows, targets []string) {
	add := func(block []string, id string, clicks []int) {
		if len(block) == 0 {
			return
		}

		if len(rows) > 0 {
			rows = append(rows, "")
			targets = append(targets, "")
		}

		start := len(rows)
		rows = append(rows, block...)
		targets = append(targets, make([]string, len(block))...)

		for _, row := range clicks {
			targets[start+row] = id
		}
	}

	drawing := false

	for i := range c.entries {
		if c.hidden(c.entries[i], drawing) || c.spacesNotice(i) {
			continue // Crush has no startup banner: PiG's logo, help, resource lists and warnings stay out
		}

		block := c.cached(&c.entries[i], width)

		if n, ok := c.entries[i].node.(fe.Lines); ok && style.Mix && blankLines(n) {
			if len(rows) > 0 { // PiG's spacer before a message: one blank row, so turns stand two rows apart
				rows = append(rows, "")
				targets = append(targets, "")
			}

			continue
		}

		add(block, c.entries[i].id, c.entries[i].clicks)

		if len(block) > 0 {
			drawing = true
		}

		if turn, ok := c.entries[i].node.(fe.AssistantTurn); ok && c.endsPrompt(i) {
			add(c.turnFooter(turn.TurnUsage, width), "", nil)
		}
	}

	if c.working != "" {
		add([]string{strings.Repeat(" ", messagePad) + c.working}, "", nil)
	}

	c.welcoming = len(rows) == 0

	if len(rows) == 0 {
		rows = c.welcome(width)
	}

	return rows, targets
}

const (
	statusRunning = "running"
	welcomeCwdMin = 8
	welcomeCwdMax = 32
	errorPad      = 2
	minErrorPath  = 12
	errorPathGap  = 2
)

// welcome is the empty-chat block: PiG, the short working directory and the first keys.
func (c *Chat) welcome(width int) []string {
	if style.Mix {
		return c.mixWelcome(width)
	}

	cwd := c.footer.Cwd
	if cwd == "" {
		cwd = "~"
	} else {
		cwd = truncate.Path(cwd, min(max(width-messagePad, welcomeCwdMin), welcomeCwdMax))
	}

	hint := cwd + " " + style.DetailSeparator + " ctrl+p commands " + style.DetailSeparator +
		" / commands " + style.DetailSeparator + " ? keys"
	lines := states.Empty(c.palette, "Truffle", hint, max(1, min(width-messagePad, maxText)))

	return prefixed(lines, strings.Repeat(" ", messagePad))
}

func isNotice(node fe.Node) bool {
	switch node.(type) {
	case fe.Lines, fe.Toast:
		return true
	default:
		return false
	}
}

// endsPrompt reports whether the turn at index i is the last one before the next prompt: no tool call follows it.
func (c *Chat) endsPrompt(i int) bool {
	if turn, ok := c.entries[i].node.(fe.AssistantTurn); !ok || turn.Streaming {
		return false
	}

	for _, e := range c.entries[i+1:] {
		switch n := e.node.(type) {
		case fe.ToolCard, fe.AssistantTurn:
			return false
		case fe.MarkdownText:
			if n.Role == fe.RoleUser {
				return true
			}
		default:
		}
	}

	return true
}

func (c *Chat) cached(e *entry, width int) []string {
	if e.lines != nil && e.width == width {
		return e.lines
	}

	e.width = width
	e.lines = c.draw(e.id, e.node, width)
	e.clicks = clickRows(e.node, e.lines)

	if e.lines == nil {
		e.lines = []string{}
	}

	return e.lines
}

func (c *Chat) dropRenderings() {
	for i := range c.entries {
		c.entries[i].lines = nil
	}
}

func (c *Chat) draw(id string, node fe.Node, width int) []string {
	switch n := node.(type) {
	case fe.MarkdownText:
		return c.drawText(n, width)
	case fe.Thinking:
		return c.thinkingLines(id, n, width, 0)
	case fe.ToolCard:
		return c.toolLines(id, n, width)
	case fe.AssistantTurn:
		return c.turnLines(id, n, width)
	case fe.Lines:
		return c.noticeLines(n, width)
	case fe.Toast:
		return c.toastLines(n, width)
	default:
		return nil
	}
}

// toastLines draws a toast: the /goal status notice as the shared key/value block, anything else as a dim notice.
func (c *Chat) toastLines(n fe.Toast, width int) []string {
	inner := max(1, textWidth(width)-messagePad)
	if lines, ok := goalStatusRows(c.palette, n.Text, inner); ok {
		return prefixed(lines, strings.Repeat(" ", messagePad))
	}

	lines := strings.Split(ansi.Wrap(n.Text, inner, ""), "\n")
	for i := range lines {
		lines[i] = c.palette.Fg(style.FgSubtle, lines[i])
	}

	return prefixed(lines, strings.Repeat(" ", messagePad))
}

// goalStatusRows lays out the /goal status notice as S13 key/value rows wrapped in width cells.
func goalStatusRows(palette style.Palette, text string, width int) ([]string, bool) {
	const keyWidth = 11 // "Stop reason"

	lines := strings.Split(text, "\n")

	labels := [...]string{"Goal", "Status", "Turns", "Tokens", "Stop reason"}
	if len(lines) < 4 || len(lines) > len(labels) {
		return nil, false
	}

	keys := make([]string, len(lines))
	values := make([]string, len(lines))

	for i, line := range lines {
		key, value, ok := strings.Cut(line, ": ")
		if !ok || key != labels[i] {
			return nil, false
		}

		keys[i], values[i] = key, value
	}

	valueWidth := max(1, width-keyWidth-1)
	rows := make([]string, 0, len(lines))

	for i := range keys {
		for j, line := range strings.Split(ansi.Wrap(values[i], valueWidth, ""), "\n") {
			if j == 0 {
				rows = append(rows, dialog.KeyValue(palette, keys[i], line, keyWidth))

				continue
			}

			rows = append(rows, strings.Repeat(" ", keyWidth+1)+palette.Fg(style.Text, line))
		}
	}

	return rows, true
}

func scalar(value any) string {
	if value == nil {
		return ""
	}

	text := fmt.Sprint(value)

	return strings.Join(strings.Fields(text), " ")
}

// scalarRaw is a string argument as it is, with its line breaks.
func scalarRaw(value any) string {
	text, _ := value.(string)

	return text
}

func number(value any) (int, bool) {
	n, ok := value.(float64)

	return int(n), ok
}

func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}

	return strconv.Itoa(n) + " " + many
}

// countLines counts the lines of text, blank ones included; a final line break does not start another line.
func countLines(text string) int {
	if text == "" {
		return 0
	}

	return strings.Count(strings.TrimSuffix(text, "\n"), "\n") + 1
}

// viewport is the scroll position of the list. The zero value follows the bottom.
type viewport struct {
	offset   int  // first visible row while detached
	detached bool // set when the user scrolls up, cleared on reaching the bottom
}

func maxOffset(total, height int) int {
	return max(0, total-height)
}

// top is the first visible row of a list of total rows shown in height rows.
func (v *viewport) top(total, height int) int {
	limit := maxOffset(total, height)
	if !v.detached {
		return limit
	}

	return min(max(v.offset, 0), limit)
}

// scroll moves the view by delta rows; reaching the bottom starts following again.
func (v *viewport) scroll(delta, total, height int) {
	limit := maxOffset(total, height)
	next := min(max(v.top(total, height)+delta, 0), limit)

	v.offset = next
	v.detached = next < limit
}

// Scroll moves the view by delta rows; a negative delta scrolls up and leaves follow mode.
func (c *Chat) Scroll(delta int) {
	c.view.scroll(delta, c.total, c.height)
}

// Top is the list row shown on the first row of the last render.
func (c *Chat) Top() int { return c.top }

// withScrollbar pads rows to width and appends the scrollbar cell of each row.
func (c *Chat) withScrollbar(rows []string, width, top int) []string {
	cells := style.Scrollbar{Total: c.total, View: c.height, Offset: top, Track: len(rows)}.Cells(c.palette, false)
	if style.Mix && top+c.height >= c.total { // the mixed look shows the bar only once the view leaves the bottom
		cells = nil
	}

	out := make([]string, len(rows))

	for i, row := range rows {
		cell := " "
		if i < len(cells) {
			cell = cells[i]
		}

		out[i] = style.Scrollbar{}.Append(ansi.Truncate(row, width, ""), width, cell)
	}

	return out
}

// compactTools are the tools whose finished calls collapse to one header line.
var compactTools = map[string]bool{ //nolint:gochecknoglobals // read-only table
	toolRead: true, toolGrep: true, toolFind: true, "ls": true, toolBash: true, toolEdit: true, toolWrite: true,
}

// Names of the tools PiG and Crush share.
const (
	toolRead  = "read"
	toolFind  = "find"
	toolGrep  = "grep"
	toolEdit  = "edit"
	toolWrite = "write"

	// toolCompress is the pig-prune tool that replaces earlier tool outputs with a summary.
	toolCompress = "compress"
)

// summary is the parts of a compact header after the tool's name.
type summary struct {
	target string // the file, pattern or command
	detail string // a dim note such as "80 lines"
	added  int    // lines a diff adds
	gone   int    // lines a diff removes
}

// summarize reads a card's arguments and output into its compact header parts.
func summarize(card fe.ToolCard) summary {
	s := summary{target: toolParams(card)}
	args := card.Arguments

	switch card.Name {
	case toolRead:
		s.target = readTarget(args, s.target)
		s.detail = plural(countLines(readText(card.Output)), "line", "lines")
	case "grep":
		s.target = scalar(args["pattern"])
		s.detail = plural(countLines(card.Output), "match", "matches")
	case toolFind:
		s.target = scalar(args["pattern"])
		s.detail = plural(countLines(card.Output), "file", "files")
	case "ls":
		s.target = firstOf(scalar(args["path"]), ".")
		s.detail = plural(countLines(card.Output), "entry", "entries")
	case toolBash:
		s.target = firstOf(scalar(args["command"]), s.target)
		s.detail = bashDetail(card)
	case "edit":
		s.target = firstOf(scalar(args["path"]), scalar(args["file_path"]), s.target)
		s.added, s.gone = diffStat(card)
	case "write":
		s.target = firstOf(scalar(args["path"]), scalar(args["file_path"]), s.target)
		s.added = countLines(scalarRaw(args["content"]))
	default:
	}

	if card.Status == fe.ToolPending || card.Status == fe.ToolRunning {
		s.detail = ""
	}

	return s
}

// readTarget is the path with the line range the call asked for, `main.go:1-80`.
func readTarget(args map[string]any, fallback string) string {
	path := firstOf(scalar(args["path"]), scalar(args["file_path"]), fallback)

	offset, hasOffset := number(args["offset"])
	limit, hasLimit := number(args["limit"])

	switch {
	case hasOffset && hasLimit && limit > 0:
		return fmt.Sprintf("%s:%d-%d", path, offset, offset+limit-1)
	case hasLimit && limit > 0:
		return fmt.Sprintf("%s:1-%d", path, limit)
	case hasOffset && offset > 1:
		return fmt.Sprintf("%s:%d-", path, offset)
	default:
		return path
	}
}

// readText is a read's output without the note PiG appends after a blank line, "[43 more lines in file. ...]".
func readText(output string) string {
	trimmed := strings.TrimRight(output, "\n ")

	i := strings.LastIndex(trimmed, "\n\n[")
	if i < 0 || !strings.HasSuffix(trimmed, "]") {
		return output
	}

	return trimmed[:i]
}

// bashDetail is `ok in 3.2s`, or the failure PiG reports with the time.
func bashDetail(card fe.ToolCard) string {
	taken := ""
	if card.Elapsed > 0 {
		taken = " in " + took(card.Elapsed)
	}

	if card.Status != fe.ToolError {
		return "ok" + taken
	}

	if code := exitCode(card.Output); code != "" {
		return "exit " + code + taken
	}

	return "failed" + taken
}

// took is an elapsed duration in the shared format.
func took(d time.Duration) string { return format.Duration(d) }

// exitCode is N from PiG's "Command exited with code N" line, or "".
func exitCode(output string) string {
	const marker = "exited with code "

	_, rest, found := strings.Cut(output, marker)
	if !found {
		return ""
	}

	digits := strings.TrimRight(strings.Fields(rest + " ")[0], ".]")

	_, err := strconv.Atoi(digits)
	if err != nil {
		return ""
	}

	return digits
}

// diffStat counts the lines a card's diff adds and removes; a diff header does not count.
func diffStat(card fe.ToolCard) (added, removed int) {
	var rows []string

	if card.Diff != nil {
		rows = strings.Split(card.Diff.Text, "\n")
	} else {
		for _, row := range card.Result {
			rows = append(rows, ansi.Strip(row))
		}
	}

	for _, row := range rows {
		switch {
		case strings.HasPrefix(row, "+++") || strings.HasPrefix(row, "---"):
		case strings.HasPrefix(row, "+"):
			added++
		case strings.HasPrefix(row, "-"):
			removed++
		default:
		}
	}

	return added, removed
}

// Target is the entry a click on row of the last render toggles, if any.
func (c *Chat) Target(row int) (id string, ok bool) {
	at := c.top + row
	if at < 0 || at >= len(c.targets) || c.targets[at] == "" {
		return "", false
	}

	return c.targets[at], true
}

// SetHover marks the entry under the pointer, "" for none, and reports whether that changed what is drawn.
func (c *Chat) SetHover(id string) bool {
	if id == c.hover {
		return false
	}

	for i := range c.entries {
		if c.entries[i].id == id || c.entries[i].id == c.hover {
			c.entries[i].lines = nil
		}
	}

	c.hover = id

	return true
}

// Toggle expands or collapses a tool card or thinking box by node id.
func (c *Chat) Toggle(id string) {
	if c.toggleCompact(id) {
		return
	}

	if c.expanded == nil {
		c.expanded = map[string]bool{}
	}

	c.expanded[id] = !c.expanded[id]

	for i := range c.entries {
		if c.entries[i].id == id {
			c.entries[i].lines = nil
		}
	}
}

// thinkingLines draws reasoning as a collapsed transcript block: a muted `Thought for 1s` header and muted body behind
// a subtle bar, with no full-width band.
func (c *Chat) thinkingLines(id string, t fe.Thinking, width int, duration time.Duration) []string {
	inner := max(1, textWidth(width)-messagePad)
	bar := c.palette.Fg(style.TextSubtle, style.BorderThin)

	if t.Hidden {
		return prefixed([]string{c.palette.Fg(style.TextMuted, "Thinking...")}, strings.Repeat(" ", messagePad))
	}

	text := readableThinking(t.Text)
	if text == "" {
		if !t.Streaming {
			return nil
		}

		return prefixed([]string{c.palette.Fg(style.TextMuted, "Thinking...")}, strings.Repeat(" ", messagePad))
	}

	label := "Thinking..."
	if !t.Streaming && duration > 0 {
		label = "Thought for " + format.Duration(duration)
	}

	header := bar + " " + c.palette.Fg(style.TextMuted, label)
	lines := c.plainMarkdown(inner, text)

	if !c.expanded[id] {
		kept, hidden := collapseTail(lines, limit(c.thinkingRows))
		if hidden > 0 {
			lines = append([]string{c.palette.Fg(style.TextMuted, hiddenHint(hidden)), ""}, kept...)
		}
	}

	for i, line := range lines {
		lines[i] = bar + " " + c.palette.Fg(style.TextMuted, line)
	}

	return append([]string{header}, lines...)
}

// readableThinking is the reasoning a person can read: the text without the encrypted reasoning tokens some providers
// stream in the same field ("rt1.0.<base64>" in delta.reasoning).
func readableThinking(text string) string {
	return strings.TrimSpace(opaqueReasoning.ReplaceAllString(text, ""))
}

// opaqueReasoning matches an encrypted reasoning token: "rt", a version, and its base64 body.
var opaqueReasoning = regexp.MustCompile(`rt\d+\.\d+\.[A-Za-z0-9+/=]+`)

// plainMarkdown is src laid out as Markdown (lists, quotes, code blocks, no emphasis marks) without colours, so the box
// paints it in one muted tone as Crush's plain renderer does for reasoning.
func (c *Chat) plainMarkdown(width int, src string) []string {
	out, err := c.md.RenderPlain(width, src)
	if err != nil {
		return strings.Split(ansi.Wrap(src, width, ""), "\n")
	}

	lines := strings.Split(out, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(ansi.Strip(line), " ")
	}

	return lines
}

// hintMark tags the hint row inside toolLines so it can be painted on its own.
const hintMark = "\x00"

// clickMarker is the text every expand hint carries.
const clickMarker = "to expand"

const (
	toolBash        = "bash"
	toolAsk         = "ask"
	todoCompleted   = "completed"
	toolTodo        = "todo"
	toolAgent       = "agent"
	toolLegacyAgent = "crush_agent"
	agentTitle      = "Agent"
)

// toolLines draws a header, its arguments in full mode, and the output on a faint block.
func (c *Chat) toolLines(id string, card fe.ToolCard, width int) []string {
	c.bodyBg = statusBg(card)

	if style.Mix {
		return c.mixTool(id, card, width)
	}

	if c.isCompact(card) {
		return c.compactLines(id, card, width)
	}

	inner := max(1, width-messagePad)
	fg := c.fgFor(id)

	lines := []string{c.toolHeader(card, inner, fg)}
	if c.look.Full {
		lines = append(lines, argumentRows(card.Name, card.Arguments, inner, fg)...)
	}

	body := toolBody(card)
	if len(body) == 0 {
		return c.railed(card, lines, width)
	}

	if !c.expanded[id] && !card.Expanded {
		kept, hidden := collapse(body, limit(c.toolRows))
		if hidden > 0 {
			body = append(slices.Clone(kept), hintMark+hiddenHint(hidden))
		}
	}

	lines = append(lines, "")
	blockWidth := max(1, inner-messagePad)
	number := (c.expanded[id] || card.Expanded) && card.Name == toolRead

	if number {
		lines = append(lines, c.bodyLinesNumbered(body, blockWidth, fg)...)
	} else {
		lines = append(lines, c.bodyLines(body, blockWidth, fg)...)
	}

	return c.railed(card, lines, width)
}

// bodyLines draws a card's body rows wrapped inside the card on the Surface band.
func (c *Chat) bodyLines(body []string, blockWidth int, fg painter) []string {
	return c.wrapBody(body, blockWidth, fg, false)
}

func (c *Chat) bodyLinesNumbered(body []string, blockWidth int, fg painter) []string {
	return c.wrapBody(body, blockWidth, fg, true)
}

//nolint:revive // numbered selects the expanded read card's line numbers
func (c *Chat) wrapBody(body []string, blockWidth int, fg painter, numbered bool) []string {
	lines := make([]string, 0, len(body))
	digits := len(strconv.Itoa(len(body)))
	rowNo := 0

	for _, row := range body {
		if text, isHint := strings.CutPrefix(row, hintMark); isHint {
			hintRow := fit(" "+text, blockWidth)
			lines = append(lines, c.hint(hintRow, blockWidth, fg))

			continue
		}

		for wrapped := range strings.SplitSeq(row, "\n") {
			rowNo++

			for piece := range strings.SplitSeq(ansi.Wrap(wrapped, max(1, blockWidth), ""), "\n") {
				text := " " + piece

				if numbered {
					prefix := fmt.Sprintf("%*d ", digits, rowNo)
					text = c.palette.Fg(style.TextMuted, prefix) + piece
				}

				text = fit(text, blockWidth)
				lines = append(lines, c.box(style.FgSubtle, text, blockWidth))
			}
		}
	}

	return lines
}

// fit cuts row to width with an ellipsis, unless only trailing blanks (a renderer's padding) overflow.
func fit(row string, width int) string {
	if ansi.StringWidth(strings.TrimRight(ansi.Strip(row), " ")) <= width {
		return ansi.Truncate(row, width, "")
	}

	return ansi.Truncate(row, width, style.Ellipsis)
}

// fgFor is the painter for a card's text: shifted while the pointer is on the card.
func (c *Chat) fgFor(id string) painter {
	if c.hover == id {
		return c.palette.FgHover
	}

	return c.palette.Fg
}

func (c *Chat) toolHeader(card fe.ToolCard, width int, fg painter) string {
	icon := c.toolIcon(card)
	if (card.Status == fe.ToolPending || card.Status == fe.ToolRunning) && c.spinner != "" {
		icon = c.spinner
	}

	prefix := blockHeader(icon, toolTitle(card.Name), style.Info, fg)
	room := max(0, width-ansi.StringWidth(ansi.Strip(prefix)))
	params := ansi.Truncate(toolParams(card), room, style.Ellipsis)

	return prefix + fg(style.FgSubtle, params)
}

// hint is the expand hint row, on the faint block like the body.
func (c *Chat) hint(row string, width int, fg painter) string {
	filler := strings.Repeat(" ", max(0, width-ansi.StringWidth(row)))

	return c.palette.Bg(style.BgLeastVisible, fg(style.FgSubtle, row)+filler)
}

// clickRows are the rows of a drawn entry that toggle it: a tool card's header, and any expand hint.
func clickRows(node fe.Node, lines []string) []int {
	var rows []int

	card, isCard := node.(fe.ToolCard)
	if isCard && style.Mix { // the whole panel toggles a mixed-look card
		for i := range lines {
			rows = append(rows, i)
		}

		return rows
	}

	if isCard && len(toolBody(card)) > 0 {
		rows = append(rows, 0)
	}

	if _, notice := node.(fe.Lines); notice {
		return rows // a skill's expansion comes from PiG's node, not from the list
	}

	for i, line := range lines {
		if i > 0 && strings.Contains(line, clickMarker) {
			rows = append(rows, i)
		}
	}

	return rows
}

var toolStatusNames = map[fe.ToolStatus]string{ //nolint:gochecknoglobals // read-only mapping
	fe.ToolDone: "done", fe.ToolError: "failed", fe.ToolCancelled: "paused",
	fe.ToolPending: statusRunning, fe.ToolRunning: statusRunning,
}

// askDismissed is the result the ask tool returns when the user dismisses its dialog; the call itself succeeded, so
// the card shows the warning status rather than done.
const askDismissed = "The user dismissed the questions without answering."

// toolStatus names the real status of a tool card: the call's status, except a dismissed ask and a blocked goal,
// which warn.
func toolStatus(card fe.ToolCard) string {
	if card.Status == fe.ToolDone {
		body := strings.TrimSpace(ansi.Strip(strings.Join(toolBody(card), "\n")))

		if card.Name == toolAsk && strings.HasPrefix(body, askDismissed) {
			return "dismissed"
		}

		if card.Name == "goal" && (card.Arguments["action"] == "blocked" ||
			strings.HasPrefix(strings.TrimSpace(ansi.Strip(card.Output)), "Goal paused as blocked:")) {
			return "blocked"
		}
	}

	if name := toolStatusNames[card.Status]; name != "" {
		return name
	}

	return statusRunning
}

func (c *Chat) toolIcon(card fe.ToolCard) string {
	spec := style.Status(toolStatus(card))

	return c.palette.Fg(spec.Token, spec.Glyph)
}

// toolBody is the rows as plain text: the result a tool's renderer drew (truffle-core's bodies) when there is
// one, else PiG's output. Tabs and carriage returns are resolved and no trailing blank row is kept.
func toolBody(card fe.ToolCard) []string {
	result := card.Result
	if card.Name == toolBash {
		result = bashResult(card)
	}

	text := cmp.Or(strings.Join(result, "\n"), card.Output)
	text = strings.NewReplacer("\r\n", "\n", "\r", "", "\t", "    ").Replace(text)
	text = strings.TrimRight(text, "\n ")

	if text == "" {
		return nil
	}

	return strings.Split(text, "\n")
}

// bashResult removes PiG's timing footer only when the preceding rows match the complete output.
func bashResult(card fe.ToolCard) []string {
	rows := card.Result

	output := strings.TrimRight(strings.ReplaceAll(card.Output, "\r", ""), "\n")
	if output == "" || len(rows) < 3 {
		return rows
	}

	lines := strings.Split(output, "\n")
	if len(rows) != len(lines)+2 || strings.TrimSpace(ansi.Strip(rows[len(lines)])) != "" ||
		!strings.HasPrefix(strings.TrimSpace(ansi.Strip(rows[len(lines)+1])), "Took ") {
		return rows
	}

	for i, line := range lines {
		if strings.TrimRight(ansi.Strip(rows[i]), " ") != strings.TrimRight(line, " ") {
			return rows
		}
	}

	return rows[:len(lines)]
}

// mainArguments are the argument names that head a tool header, in order of preference.
var mainArguments = []string{ //nolint:gochecknoglobals // read-only table
	"command", "path", "file_path", "pattern", "query", "url", "file", "name",
}

// toolParams is a short summary, or PiG's own header while arguments are still streaming in.
func toolParams(card fe.ToolCard) string {
	if card.Arguments == nil {
		return card.Header
	}

	if text, ok := summaryParams(card); ok {
		return text
	}

	if card.Name == toolAgent || strings.HasPrefix(card.Name, toolLegacyAgent) {
		return agentParams(card)
	}

	for _, key := range mainArguments {
		if value, ok := card.Arguments[key].(string); ok && value != "" {
			return scalar(value)
		}
	}

	return ""
}

func agentParams(card fe.ToolCard) string {
	action := scalar(card.Arguments["action"])
	if action == "" {
		action = strings.TrimPrefix(card.Name, "crush_agent_")
		if action == card.Name || card.Name == toolLegacyAgent {
			action = "run"
		}
	}

	target := firstOf(scalar(card.Arguments["id"]), scalar(card.Arguments["mode"]))
	if action == "run" {
		target = firstOf(scalar(card.Arguments["mode"]), scalar(card.Arguments["id"]))
	}

	return strings.TrimSpace(action + " " + target)
}

// summaryParams is the header text of the tools whose arguments Crush sums up instead of listing.
func summaryParams(card fe.ToolCard) (string, bool) {
	if todos, ok := card.Arguments["todos"].([]any); ok && card.Name == toolTodo {
		return todoParams(todos), true
	}

	if ids, ok := card.Arguments["tool_call_ids"].([]any); ok && card.Name == toolCompress {
		return compressParams(len(ids)), true
	}

	return "", false
}

// todoParams is Crush's to-do header text: `done/total · task in progress`.
func todoParams(todos []any) string {
	done, current := 0, ""

	for _, raw := range todos {
		fields, _ := raw.(map[string]any)

		switch fields["status"] {
		case todoCompleted:
			done++
		case "in_progress":
			current = cmp.Or(scalar(fields["activeForm"]), scalar(fields["content"]))
		default:
		}
	}

	text := fmt.Sprintf("%d/%d", done, len(todos))
	if current != "" {
		text += " " + style.DetailSeparator + " " + current
	}

	return text
}

// compressParams is the header text of a compress call: how many tool outputs it replaces.
func compressParams(n int) string {
	if n == 1 {
		return "1 output"
	}

	return fmt.Sprintf("%d outputs", n)
}

// toolTitles are Crush's names for the tools it shares with PiG.
var toolTitles = map[string]string{ //nolint:gochecknoglobals // the one display-name map
	toolRead: "Read", toolFind: "Find", "ls": "List", toolGrep: "Grep", toolBash: "Bash",
	toolEdit: "Edit", toolWrite: "Write", "lsp_diagnostics": "Diagnostics", toolTodo: "To-Do",
	toolCompress: "Compress", toolAgent: agentTitle, toolLegacyAgent: agentTitle,
	"crush_agent_status": agentTitle, "crush_agent_steer": agentTitle, "crush_agent_stop": agentTitle,
}

// toolTitle is the header name: Crush's where it has one, else the tool name with words capitalised.
func toolTitle(name string) string {
	if title, ok := toolTitles[name]; ok {
		return title
	}

	words := strings.Fields(strings.ReplaceAll(name, "_", " "))
	for i, word := range words {
		words[i] = titleCase(word)
	}

	return strings.Join(words, " ")
}

func titleCase(name string) string {
	runes := []rune(name)
	if len(runes) == 0 {
		return name
	}

	runes[0] = unicode.ToUpper(runes[0])

	return string(runes)
}

const (
	collapsedLines = 10 // Crush's responseContextHeight

	hiddenFormat    = style.Ellipsis + " %d more lines " + style.DetailSeparator + " space to expand"
	mixHiddenFormat = "+%d lines · ctrl+o to expand"
)

// collapse keeps the first limit lines of a block that is longer than limit+1; hiding a single line would save no room.
func collapse(lines []string, limit int) (kept []string, hidden int) {
	if len(lines) <= limit+1 {
		return lines, 0
	}

	return lines[:limit], len(lines) - limit
}

// collapseTail is collapse keeping the last limit lines.
func collapseTail(lines []string, limit int) (kept []string, hidden int) {
	if len(lines) <= limit+1 {
		return lines, 0
	}

	return lines[len(lines)-limit:], len(lines) - limit
}

func hiddenHint(hidden int) string {
	if style.Mix { // space expands only a card that was clicked, with the composer empty; a click always does
		return fmt.Sprintf(mixHiddenFormat, hidden)
	}

	return fmt.Sprintf(hiddenFormat, hidden)
}

func (c *Chat) turnLines(id string, turn fe.AssistantTurn, width int) []string {
	var out []string

	add := func(rows []string) {
		if len(rows) == 0 {
			return
		}

		if len(out) > 0 {
			out = append(out, "")
		}

		out = append(out, rows...)
	}

	header := c.assistantHeader() // the first text of the turn carries it

	var duration time.Duration
	if turn.TurnUsage != nil {
		duration = turn.TurnUsage.Duration
	}

	for _, part := range turn.Parts {
		if part.Thinking != nil {
			add(c.thinkingLines(id, *part.Thinking, width, duration))
		}

		if part.Markdown != nil {
			text := c.turnText(*part.Markdown, width, header)
			if len(text) > 0 {
				header = ""
			}

			add(text)
		}
	}

	add(c.errorLines(turn.TerminalError, width))

	return out
}

// turnText draws one text part of a turn; header, when set, is the block header to put above the first one.
func (c *Chat) turnText(text fe.MarkdownText, width int, header string) []string {
	if strings.TrimSpace(text.Text) == "" {
		return nil
	}

	if text.Role == fe.RoleUser {
		return c.userLines(text.Text, width)
	}

	body := c.assistantBody(text.Text, width) // already behind the assistant bar
	if header == "" {
		return body
	}

	return append([]string{header}, body...)
}

// turnFooter is `◇ model via provider in <dur> · <tok/s> · in <n> · out <n> · cache <pct>`, drawn after the last
// assistant message of a prompt; only the figures the turn has show.
func (c *Chat) turnFooter(usage *fe.TurnUsage, width int) []string {
	if usage == nil || c.footer.Model == "" {
		return nil
	}

	if style.Mix {
		return c.mixTurnFooter(usage, width)
	}

	text := c.palette.Fg(style.FgSubtle, style.ModelIcon) + " " + c.palette.Fg(style.FgMoreSubtle, c.footer.Model)

	if c.footer.Provider != "" {
		text += " " + c.palette.Fg(style.FgSubtle, "via "+c.footer.Provider)
	}

	text += " " + c.palette.Fg(style.FgSubtle, strings.Join(turnFigures(usage), " "+style.DetailSeparator+" "))

	return []string{ansi.Truncate(strings.Repeat(" ", messagePad)+text, width, style.Ellipsis)}
}

// minSpeedTime is the shortest turn whose output speed means anything.
const minSpeedTime = 200 * time.Millisecond

// turnFigures are the footer's parts after the model: the time, the output speed, the tokens in and out, and the share
// of the prompt the cache served.
func turnFigures(u *fe.TurnUsage) []string {
	parts := []string{"in " + format.Duration(u.Duration)}

	if u.Output > 0 && u.Duration >= minSpeedTime {
		parts = append(parts, format.Speed(float64(u.Output)/u.Duration.Seconds()))
	}

	if u.Input > 0 {
		parts = append(parts, "in "+style.Compact(u.Input))
	}

	if u.Output > 0 {
		parts = append(parts, "out "+style.Compact(u.Output))
	}

	if prompt := u.CacheRead + u.Input; prompt > 0 {
		parts = append(parts, "cache "+format.Percent(float64(u.CacheRead)*percentOf/float64(prompt)))
	}

	return parts
}

const percentOf = 100

// running reports whether the call has not finished yet.
func running(card fe.ToolCard) bool {
	return card.Status == fe.ToolPending || card.Status == fe.ToolRunning
}
