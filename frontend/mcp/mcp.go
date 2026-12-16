// Package mcp is the MCP & LSP overlay and the crush-mcp report behind it.
package mcp

import (
	"strconv"
	"strings"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/style"
)

// Data is the crush-mcp report.
type Data struct {
	UserFile       string   `json:"userFile"`
	ProjectFile    string   `json:"projectFile"`
	ProjectTrusted bool     `json:"projectTrusted"`
	Error          string   `json:"error,omitempty"`
	Servers        []Server `json:"servers"`
	LSPs           []LSP    `json:"lsps"`
	LSPNote        string   `json:"lspNote"`
}

// Server is one merged MCP server entry.
type Server struct {
	Name        string   `json:"name"`
	Scope       string   `json:"scope"`
	Source      string   `json:"source"`
	Enabled     bool     `json:"enabled"`
	Exposure    string   `json:"exposure"`
	Tools       int      `json:"tools"`
	ToolNames   []string `json:"toolNames"`
	State       string   `json:"state"`
	Description string   `json:"description"`
	Command     string   `json:"command"`
	Args        []string `json:"args"`
	URL         string   `json:"url"`
	Override    bool     `json:"override"`
}

// LSP is one language server as pig-lsp reports it.
type LSP struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
	Errors   int    `json:"errors"`
	Warnings int    `json:"warnings"`
}

// Action is what the frontend does after a key in the overlay.
type Action int

// The actions of [View.Key].
const (
	None Action = iota
	Close
	Send
)

// View is the MCP & LSP overlay. The zero value is ready; Open resets it.
type View struct {
	dialog.Pane // the page scrolls; Scroll, Page, Top and Bottom are its keys

	Data Data
	// Cursor is the index into the visible servers on the list page.
	Cursor int

	depth    dialog.Depth // the page of one server is one level down
	focus    string       // name of the server whose detail shows
	filter   editor.Field // the name filter, kept between opens of the filter row
	filterOn bool
	input    *editor.Field // the open add or edit form
	edit     bool          // the form edits a server instead of adding one
	editName string        // name of the server the edit form replaces
	project  bool          // the add form targets the trusted project file
	confirm  string        // server whose removal waits for y/n
	confirmP string        // scope of the removal waiting for y/n
	send     string        // command the frontend sends after a Send action
}

// Open starts on the list page with the first server focused.
func (v *View) Open() {
	*v = View{Data: v.Data}
	v.Follow()
}

// Detailed reports whether a server's detail page shows.
func (v *View) Detailed() bool { return v.depth.Deep() }

// Command is the /mcp-lsp command to send after a [Send] action.
func (v *View) Command() string { return v.send }

// Click opens the detail of the server at index on the list page and reports whether it did.
func (v *View) Click(index int) bool {
	if !v.listMode() || index < 0 || index >= len(v.Data.Servers) {
		return false
	}

	v.focus = v.Data.Servers[index].Name
	v.Rewind()
	v.depth.Push()

	return true
}

// Key handles one key press. taken is false for what must reach PiG: terminal replies and ctrl+c.
func (v *View) Key(input string) (Action, bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return None, false
	}

	if k.Release {
		return None, true
	}

	v.send = ""

	switch {
	case v.confirm != "":
		return v.confirmKey(k), true
	case v.input != nil:
		return v.inputKey(k), true
	case v.filterOn:
		return v.filterKey(k), true
	case k.Plain():
		return v.plain(k.Text), true
	default:
		return v.named(k), true
	}
}

func (v *View) confirmKey(k keys.Key) Action {
	switch {
	case k.Plain() && k.Text == "y", k.Name == keys.Enter:
		cmd := "/mcp-lsp remove " + scopeFlag(v.confirmP) + v.confirm
		v.confirm, v.confirmP = "", ""

		return v.emit(cmd)
	case k.Plain() && k.Text == "n", k.Name == keys.Escape:
		v.confirm, v.confirmP = "", ""

		return None
	default:
		return None
	}
}

func (v *View) inputKey(k keys.Key) Action {
	if k.Name == keys.Escape {
		v.input = nil

		return None
	}

	if k.Name == keys.Enter {
		text := strings.TrimSpace(v.input.String())
		if text == "" {
			return None
		}

		cmd := "/mcp-lsp add "

		if v.project {
			cmd += "-l "
		}

		cmd += text
		v.input = nil

		return v.emit(cmd)
	}

	v.input.Press(k)

	return None
}

//nolint:exhaustive // every key other than enter and escape edits the filter text
func (v *View) filterKey(k keys.Key) Action {
	switch k.Name {
	case keys.Escape:
		v.filter = editor.NewField("")
		v.filterOn = false
		v.Cursor = 0
		v.Restart()
	case keys.Enter:
		v.filterOn = false
	default:
		v.filter.Press(k)
		v.Cursor = 0
		v.Restart()
	}

	return None
}

func (v *View) plain(text string) Action {
	if v.Detailed() {
		return v.detailPlain(text)
	}

	return v.listPlain(text)
}

func (v *View) detailPlain(text string) Action {
	switch text {
	case "q":
		return Close
	case "e":
		return v.toggleCurrent()
	case "x":
		return v.cycleExposure()
	case "i":
		v.startEdit()
	case "d":
		v.startConfirm()
	case "k":
		v.Scroll(-1)
	case "j":
		v.Scroll(1)
	case "g":
		v.Top()
	case "G":
		v.Bottom()
	default:
	}

	return None
}

//nolint:cyclop // one arm per printable action key
func (v *View) listPlain(text string) Action {
	switch text {
	case "q":
		return Close
	case "a":
		v.startAdd()
	case "i":
		v.startEdit()
	case "e":
		return v.toggleCurrent()
	case "x":
		return v.cycleExposure()
	case "d":
		v.startConfirm()
	case "r":
		return v.emit("/mcp-lsp reload")
	case "s":
		if v.Data.ProjectTrusted {
			v.project = !v.project
		}
	case "/":
		v.filterOn = true
		v.filter = editor.NewField("")
		v.Restart()
	case "j":
		v.move(1)
	case "k":
		v.move(-1)
	case "g":
		v.Cursor = 0
		v.Follow()
	case "G":
		v.Cursor = max(len(v.visible())-1, 0)
		v.Follow()
	default:
	}

	return None
}

func (v *View) named(k keys.Key) Action {
	cmd := dialog.Bind(k)

	if v.Detailed() {
		switch {
		case k.Name == keys.Backspace, cmd == dialog.CmdClose, cmd == dialog.CmdLeft:
			v.back()
		case cmd == dialog.CmdSelect:
		default:
			v.scroll(cmd)
		}

		return None
	}

	switch cmd { //nolint:exhaustive // only closing, selecting and moving act on the list
	case dialog.CmdClose, dialog.CmdLeft:
		return Close
	case dialog.CmdSelect:
		v.activate()
	default:
		v.moveCmd(cmd)
	}

	return None
}

func (v *View) scroll(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moving commands scroll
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

func (v *View) moveCmd(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moving commands move the cursor
	case dialog.CmdUp:
		v.move(-1)
	case dialog.CmdDown:
		v.move(1)
	case dialog.CmdPageUp:
		v.move(-v.Rows())
	case dialog.CmdPageDown:
		v.move(v.Rows())
	case dialog.CmdTop:
		v.Cursor = 0
		v.Follow()
	case dialog.CmdBottom:
		v.Cursor = max(len(v.visible())-1, 0)
		v.Follow()
	default:
	}
}

func (v *View) move(delta int) {
	items := v.visible()
	if len(items) == 0 {
		v.Cursor = 0

		return
	}

	v.Cursor = min(max(v.Cursor+delta, 0), len(items)-1)
	v.Follow()
}

func (v *View) activate() {
	s, ok := v.current()
	if !ok {
		return
	}

	v.focus = s.Name
	v.Rewind()
	v.depth.Push()
}

func (v *View) back() {
	if v.depth.Back() {
		v.Restart()
	}
}

func (v *View) emit(cmd string) Action {
	v.send = cmd

	return Send
}

func (v *View) startAdd() {
	field := editor.NewField("")
	v.input, v.edit, v.editName = &field, false, ""
}

func (v *View) startEdit() {
	s, ok := v.current()
	if !ok {
		return
	}

	text := s.Name
	if s.URL != "" {
		text += " --url " + s.URL
	} else {
		text += " " + s.Command
		if len(s.Args) > 0 {
			text += " " + strings.Join(s.Args, " ")
		}
	}

	field := editor.NewField(text)
	v.input, v.edit, v.editName = &field, true, s.Name
	v.project = s.Scope == scopeProject
}

func (v *View) startConfirm() {
	s, ok := v.current()
	if !ok {
		return
	}

	v.confirm, v.confirmP = s.Name, s.Scope
}

func (v *View) toggleCurrent() Action {
	s, ok := v.current()
	if !ok {
		return None
	}

	verb := "enable"
	if s.Enabled {
		verb = "disable"
	}

	return v.emit("/mcp-lsp " + verb + " " + scopeFlag(s.Scope) + s.Name)
}

func (v *View) cycleExposure() Action {
	s, ok := v.current()
	if !ok {
		return None
	}

	modes := []string{"codemode", "deferred", "direct", "hidden"}
	at := 0

	for i, m := range modes {
		if m == s.Exposure {
			at = i

			break
		}
	}

	return v.emit("/mcp-lsp exposure " + scopeFlag(s.Scope) + s.Name + " " + modes[(at+1)%len(modes)])
}

type visibleServer struct {
	index  int
	server Server
}

func (v *View) visible() []visibleServer {
	query := strings.ToLower(v.filter.String())
	out := make([]visibleServer, 0, len(v.Data.Servers))

	for i, s := range v.Data.Servers {
		if query != "" && !matches(s, query) {
			continue
		}

		out = append(out, visibleServer{index: i, server: s})
	}

	return out
}

func matches(s Server, query string) bool {
	for _, field := range []string{s.Name, s.Description, s.Command, s.URL, s.State} {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}

	return false
}

func (v *View) current() (Server, bool) {
	items := v.visible()

	if v.Detailed() {
		for _, it := range items {
			if it.server.Name == v.focus {
				return it.server, true
			}
		}

		return Server{}, false
	}

	if len(items) == 0 {
		return Server{}, false
	}

	at := min(max(v.Cursor, 0), len(items)-1)

	return items[at].server, true
}

func (v *View) listMode() bool {
	return !v.Detailed() && v.input == nil && v.confirm == ""
}

func scopeFlag(scope string) string {
	if scope == scopeProject {
		return "-l "
	}

	return ""
}

const (
	pad          = 1
	barCells     = 1
	gapCells     = 2
	keyWidth     = 9
	titleMCP     = "MCP & LSP"
	scopeUser    = "user"
	scopeProject = "project"
	emptyNote    = "No MCP servers configured. Press a to add one."
)

// layout is one page of the overlay.
type layout struct {
	title    string
	parts    []string
	rowAt    []string
	itemLine []int
	focused  int
}

// Render draws the overlay centred in area; hover is the index of the server row under the pointer, -1 for none.
func (v *View) Render(palette style.Palette, area dialog.Area, hover int) dialog.Block {
	width, height := dialog.Size(area)
	text := max(1, width-dialog.BorderCells-pad*gapCells-barCells)

	l := v.page(palette, text, hover)

	v.Fit(len(l.parts), height)

	if len(l.itemLine) > 0 {
		v.Reveal(l.itemLine, min(max(l.focused, 0), len(l.itemLine)-1))
	} else {
		v.Scroll(0)
	}

	lines := dialog.Render(palette, width, dialog.Frame{
		Title: l.title, TitleInfo: v.titleInfo(palette), Parts: v.Visible(palette, l.parts, text, pad),
		Help: dialog.HelpLine(palette, v.hints(), width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(lines))

	var list *dialog.ListHit
	if v.listMode() {
		list = v.Hits(l.rowAt)
	}

	return dialog.Block{Lines: lines, X: x, Y: y, List: list}
}

func (v *View) page(palette style.Palette, text, hover int) layout {
	switch {
	case v.confirm != "":
		return v.confirmPage(palette, text)
	case v.input != nil:
		return v.inputPage(palette)
	case v.Detailed():
		return v.detailPage(palette, text)
	default:
		return v.listPage(palette, text, hover)
	}
}

func (v *View) confirmPage(palette style.Palette, text int) layout {
	msg := "Remove " + v.confirm + " from the " + v.confirmP + " mcp.json? This cannot be undone."

	return layout{
		title: "Remove MCP server", parts: dialog.Wrap(palette, style.FgBase, msg, text), focused: -1,
	}
}

func (v *View) inputPage(palette style.Palette) layout {
	title := "Add MCP server"
	if v.edit {
		title = "Edit " + v.editName
	}

	scope := "user file"
	if v.project {
		scope = "project file (trusted)"
	}

	return layout{
		title: title, focused: -1,
		parts: []string{
			palette.Fg(style.FgSubtle, "Scope: "+scope),
			"",
			palette.Fg(style.Primary, "> ") + v.input.String() + palette.Fg(style.Primary, "▏"),
			"",
			palette.Fg(style.FgMostSubtle, "Enter a name and command, or a name and --url <url>."),
		},
	}
}

func (v *View) detailPage(palette style.Palette, text int) layout {
	s, ok := v.current()
	if !ok {
		return layout{title: titleMCP, parts: []string{palette.Fg(style.FgMostSubtle, "Server no longer in the report.")}}
	}

	kv := func(key, value string) string {
		return dialog.KeyValue(palette, key, dialog.Cut(value, text-keyWidth-1), keyWidth)
	}

	tools := "none"
	if len(s.ToolNames) > 0 {
		tools = strings.Join(s.ToolNames, ", ")
	}

	transport := s.URL
	if transport == "" {
		transport = strings.TrimSpace(strings.Join(append([]string{s.Command}, s.Args...), " "))
	}

	enabled := "off"
	if s.Enabled {
		enabled = "on"
	}

	lines := []string{
		kv("Server", s.Name),
		kv("Scope", s.Scope+" "+style.DetailSeparator+" "+s.Source),
		kv("State", s.State),
		kv("Enabled", enabled),
		kv("Exposure", s.Exposure),
		kv("Tools", strconv.Itoa(s.Tools)+" "+style.DetailSeparator+" "+tools),
		kv("Transport", transport),
	}

	if s.Description != "" {
		lines = append(lines, kv("Description", s.Description))
	}

	if s.Override {
		lines = append(lines, kv("Override", "only enabled, exposure and description; user transport stays"))
	}

	lines = append(lines, kv("Auth", "PiG /mcp or pig mcp login"))

	return layout{title: titleMCP, parts: lines, focused: -1}
}

func (v *View) listPage(palette style.Palette, text, hover int) layout {
	var parts, rowAt []string

	put := func(line, item string) {
		parts = append(parts, line)
		rowAt = append(rowAt, item)
	}

	if v.filterOn || v.filter.String() != "" {
		put(palette.Fg(style.Primary, "/ ")+v.filter.String()+palette.Fg(style.Primary, "▏"), "")
		put("", "")
	}

	if v.Data.Error != "" {
		for _, line := range dialog.Wrap(palette, style.Warning, "Report: "+v.Data.Error, text) {
			put(line, "")
		}

		put("", "")
	}

	put(dialog.SectionHeader(palette, "MCP servers", text), "")

	items := v.visible()
	if len(items) == 0 {
		msg := emptyNote
		if len(v.Data.Servers) > 0 {
			msg = "No server matches the filter."
		}

		for _, line := range dialog.Wrap(palette, style.FgMostSubtle, msg, text) {
			put(line, "")
		}
	}

	v.Cursor = min(max(v.Cursor, 0), max(len(items)-1, 0))
	itemLine := make([]int, 0, len(items))

	for i, it := range items {
		itemLine = append(itemLine, len(parts))

		put(serverRow(palette, it.server, text, i == v.Cursor, it.index == hover), dialog.ItemID(it.index))
	}

	for _, line := range v.lspLines(palette, text) {
		put(line, "")
	}

	return layout{title: titleMCP, parts: parts, rowAt: rowAt, itemLine: itemLine, focused: v.Cursor}
}

// lspLines is the blank separator, the LSPs section and the read-only note below it.
func (v *View) lspLines(palette style.Palette, text int) []string {
	lines := []string{"", dialog.SectionHeader(palette, "LSPs", text), ""}

	if len(v.Data.LSPs) == 0 {
		lines[2] = palette.Fg(style.FgMostSubtle, "None")
	}

	for _, lsp := range v.Data.LSPs {
		lines = append(lines, lspRow(palette, lsp, text))
	}

	if v.Data.LSPNote != "" {
		lines = append(lines, "")
		lines = append(lines, dialog.Wrap(palette, style.FgMostSubtle, v.Data.LSPNote, text)...)
	}

	return lines
}

func serverRow(palette style.Palette, s Server, text int, focused, hover bool) string {
	token := style.Info

	switch s.State {
	case "connected":
		token = style.Success
	case "disabled":
		token = style.FgMostSubtle
	default:
	}

	icon := palette.Fg(token, style.StatusDot)
	name := palette.Fg(style.FgBase, s.Name)
	desc := s.State + " " + style.DetailSeparator + " " + plural(s.Tools, "tool") + " " + style.DetailSeparator + " " +
		s.Scope

	if s.Override {
		desc += " override"
	}

	desc = palette.Fg(style.FgSubtle, dialog.Cut(desc, max(text-4-len(s.Name), 1)))
	row := "  " + icon + " " + name + "  " + desc

	return dialog.HighlightRow(palette, row, text, focused, hover)
}

func lspRow(palette style.Palette, lsp LSP, text int) string {
	token := style.FgMostSubtle

	switch lsp.State {
	case "ready":
		token = style.Success
	case "starting":
		token = style.Warning
	case "error":
		token = style.Error
	default:
	}

	parts := []string{lsp.State}
	if lsp.Error != "" {
		parts = append(parts, lsp.Error)
	}

	if lsp.Errors > 0 {
		parts = append(parts, style.ErrorIcon+" "+strconv.Itoa(lsp.Errors))
	}

	if lsp.Warnings > 0 {
		parts = append(parts, style.WarningIcon+" "+strconv.Itoa(lsp.Warnings))
	}

	desc := palette.Fg(style.FgSubtle, dialog.Cut(strings.Join(parts, " "+style.DetailSeparator+" "),
		max(text-4-len(lsp.Name), 1)))

	return "  " + palette.Fg(token, style.StatusDot) + " " + palette.Fg(style.FgBase, lsp.Name) + "  " + desc
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(n) + " " + noun + "s"
}

func (v *View) titleInfo(palette style.Palette) string {
	if v.Detailed() {
		s, ok := v.current()
		if ok {
			return " " + palette.Fg(style.FgMostSubtle, s.Name)
		}

		return ""
	}

	connected := 0

	for _, s := range v.Data.Servers {
		if s.State == "connected" {
			connected++
		}
	}

	if len(v.Data.Servers) == 0 {
		return ""
	}

	return " " + palette.Fg(style.FgMostSubtle, plural(len(v.Data.Servers), "server")+" "+
		style.DetailSeparator+" "+strconv.Itoa(connected)+" connected")
}

func (v *View) hints() []dialog.Hint {
	switch {
	case v.confirm != "":
		return []dialog.Hint{{Key: "y", Desc: "confirm"}, {Key: "n/esc", Desc: "cancel"}}
	case v.input != nil:
		return []dialog.Hint{{Key: dialog.KeyEnter, Desc: "send"}, {Key: "esc", Desc: "cancel"}}
	case v.filterOn:
		return []dialog.Hint{{Key: dialog.KeyEnter, Desc: "apply"}, {Key: "esc", Desc: "clear"}}
	case v.Detailed():
		return []dialog.Hint{
			dialog.HintScroll, dialog.HintPages, dialog.HintBack,
			{Key: "e", Desc: "on/off"},
			{Key: "x", Desc: "exposure"},
			{Key: "i", Desc: "edit"},
			{Key: "d", Desc: "remove"},
		}
	default:
		hints := []dialog.Hint{
			dialog.HintChoose,
			{Key: dialog.KeyEnter, Desc: "detail"},
			{Key: "a", Desc: "add"},
			{Key: "e", Desc: "on/off"},
			{Key: "x", Desc: "exposure"},
			{Key: "d", Desc: "remove"},
			{Key: "r", Desc: "reload"},
			{Key: "/", Desc: "filter"},
		}

		if v.Data.ProjectTrusted {
			scope := scopeProject
			if v.project {
				scope = scopeUser
			}

			hints = append(hints, dialog.Hint{Key: "s", Desc: "add to " + scope})
		}

		return append(hints, dialog.HintClose)
	}
}
