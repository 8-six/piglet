package frontend

// The box layout's work pages (TRUFFLE_STYLE=mix, TRUFFLE_LAYOUT=box), after Claude Code's background-tasks dialog:
// each count on the box's top border opens its own page in the composer's place. The subagents and the background
// jobs are lists with a cursor, and enter opens one item's details; the to-dos are a checklist. A prototype, not part
// of the shipped frontend.

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/agents"
	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/layout"
	"github.com/8-six/truffle/frontend/sidebar"
	"github.com/8-six/truffle/frontend/style"
)

// The work pages, in the order of their counts on the border.
const (
	pageAgents = "agents"
	pageJobs   = "jobs"
	pageTodos  = "todos"
)

const (
	workListRows = 8 // the rows a page's list shows before it scrolls
	promptRows   = 3 // the rows of a subagent's prompt on its details page
	fieldCells   = 9 // the label column of a details page
)

// workChip is one count on the box's top border and the page it opens.
type workChip struct{ page, text string }

// bgJob is a running background job: its command and when the frontend first saw it run.
type bgJob struct {
	command string
	since   time.Time
}

// workChips are the counts on the border: "2 subagents running", "1 bg job", "1/4 to-dos", or the short forms for a
// narrow box.
//
//nolint:revive // the long or the short forms
func workChips(live sidebar.Live, foot fe.Footer, short bool) []workChip {
	var chips []workChip

	if short {
		if n := live.Agents.Active(); n > 0 {
			chips = append(chips, workChip{pageAgents, agents.Plural(n, "agent")})
		}
	} else if c := sidebar.RunningCount(live); c != "" {
		chips = append(chips, workChip{pageAgents, c})
	}

	if n := len(bgCommands(foot)); n > 0 {
		text := agents.Plural(n, "bg job")
		if short {
			text = strconv.Itoa(n) + " bg"
		}

		chips = append(chips, workChip{pageJobs, text})
	}

	if c := sidebar.TodoCount(live); c != "" {
		if short {
			c = strings.TrimSuffix(c, " to-dos") + " todos"
		}

		chips = append(chips, workChip{pageTodos, c})
	}

	return chips
}

// workChipText joins the chips: "2 subagents running · 1 bg job · 1/4 to-dos".
func workChipText(chips []workChip) string {
	parts := make([]string, len(chips))
	for i, c := range chips {
		parts[i] = c.text
	}

	return strings.Join(parts, " · ")
}

// workTitle is the counts in their long form, or "" when nothing runs and there are no to-dos.
func workTitle(live sidebar.Live, foot fe.Footer) string {
	return workChipText(workChips(live, foot, false))
}

// shortWorkTitle is the counts for a narrow box: "2 agents · 1 bg · 1/4 todos".
func shortWorkTitle(live sidebar.Live, foot fe.Footer) string {
	return workChipText(workChips(live, foot, true))
}

// workPages are the pages that have something to show, in the border's order.
func (s *session) workPages() []string {
	chips := workChips(s.live.view(), s.foot, false)
	pages := make([]string, len(chips))

	for i, c := range chips {
		pages[i] = c.page
	}

	return pages
}

// page is the page the card shows: the one picked, or the first with something to show when the picked one emptied.
func (s *session) page() string {
	pages := s.workPages()
	for _, p := range pages {
		if p == s.workPage {
			return p
		}
	}

	if len(pages) > 0 {
		return pages[0]
	}

	return ""
}

// workCounts paints the counts on the top border of the box e, each its own click target: muted while the composer
// shows, the open page's count in the accent while the card does, brighter under the pointer. The ▸ in front toggles
// the card.
func (s *session) workCounts(chips []workChip, e layout.Rect) string {
	if len(chips) == 0 {
		return ""
	}

	p := s.palette
	glyph := "▸"
	open := ""

	if s.workOpen {
		glyph, open = "▾", s.page()
	}

	sep := " · "
	cells := ansi.StringWidth(glyph) + 1 + ansi.StringWidth(workChipText(chips))
	x := e.X + e.W - 3 - cells //nolint:mnd // " ─╮" after the text

	toggle := hotID(kindWork, workTarget)
	s.hot.Add(hotTarget{ID: toggle, Row: e.Y, From: x, To: x + 1})

	var out strings.Builder

	_, _ = out.WriteString(s.hot.Paint(p, toggle, style.TextMuted, glyph) + " ")
	x += ansi.StringWidth(glyph) + 1

	for i, c := range chips {
		if i > 0 {
			_, _ = out.WriteString(p.Fg(style.FgMoreSubtle, sep))
			x += ansi.StringWidth(sep)
		}

		id := hotID(kindWork, c.page)
		w := ansi.StringWidth(c.text)
		s.hot.Add(hotTarget{ID: id, Row: e.Y, From: x, To: x + w})

		if c.page == open {
			_, _ = out.WriteString(style.Strong(s.hot.Paint(p, id, style.Accent, c.text)))
		} else {
			_, _ = out.WriteString(s.hot.Paint(p, id, style.TextMuted, c.text))
		}

		x += w
	}

	return out.String()
}

// workClick acts on a click on the border: the ▸ toggles the card, a count opens its page or, when that page is the
// one showing, closes the card.
func (s *session) workClick(name string) {
	if layoutVariant != variantBox {
		return
	}

	if name == workTarget {
		s.toggleWork()

		return
	}

	if s.workOpen && s.page() == name && !s.workDetail {
		s.workOpen = false

		return
	}

	s.openPage(name)
}

// openPage shows the page with its cursor on the first item.
func (s *session) openPage(name string) {
	s.workOpen, s.workPage, s.workSel, s.workDetail = true, name, 0, false
}

// toggleWork shows the card on the page last open, or the composer again.
func (s *session) toggleWork() {
	if layoutVariant != variantBox {
		return
	}

	if s.workOpen {
		s.workOpen = false

		return
	}

	s.openPage(s.page())
}

// turnPage moves to the next page with something to show, or the one before when by is -1.
func (s *session) turnPage(by int) {
	pages := s.workPages()
	if len(pages) < 2 { //nolint:mnd // one page has nowhere to turn
		return
	}

	at := 0

	for i, p := range pages {
		if p == s.page() {
			at = i
		}
	}

	s.openPage(pages[(at+by+len(pages))%len(pages)])
}

// pageItems is how many items the open page lists.
func (s *session) pageItems() int {
	switch s.page() {
	case pageAgents:
		return len(liveRuns(s.live.view()))
	case pageJobs:
		return len(bgCommands(s.foot))
	case pageTodos:
		return len(s.live.view().Tasks)
	default:
		return 0
	}
}

// workKey takes alt+w or ctrl+shift+w, which toggle the card, and the card's own keys while it shows: up and down move
// the cursor, enter opens the item's details, left, right and tab turn the page, and esc goes back from the details or
// closes the card. Any other key closes the card and goes on to the composer.
//
//nolint:cyclop // one branch per key of the work pages
func (s *session) workKey(input string) bool {
	if layoutVariant != variantBox {
		return false
	}

	k, ok := keys.Parse(input)
	if !ok || k.Release || keys.IsTerminalReply(input) {
		return false
	}

	toggles := k.Name == keys.Text && strings.EqualFold(k.Text, "w") && (k.Alt && !k.Ctrl || k.Ctrl && k.Shift && !k.Alt)
	lists := s.page() != pageTodos && !s.workDetail

	switch {
	case toggles:
		s.toggleWork()
	case !s.workOpen:
		return false
	case k.Name == keys.Escape && s.workDetail:
		s.workDetail = false
	case k.Name == keys.Escape:
		s.workOpen = false
	case k.Name == keys.Up && lists:
		s.workSel = max(0, s.workSel-1)
	case k.Name == keys.Down && lists:
		s.workSel = min(max(0, s.pageItems()-1), s.workSel+1)
	case k.Name == keys.Enter && lists && s.pageItems() > 0:
		s.workDetail = true
	case k.Name == keys.Right, k.Name == keys.Tab && !k.Shift:
		s.turnPage(1)
	case k.Name == keys.Left, k.Name == keys.Tab && k.Shift:
		s.turnPage(-1)
	default:
		s.workOpen = false

		return false
	}

	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// workHints are the keys of the page that shows, for the row under the box.
func (s *session) workHints() []dialog.Hint {
	turn := dialog.Hint{Key: "←→", Desc: "page"}
	if len(s.workPages()) < 2 { //nolint:mnd // one page has nowhere to turn
		turn = dialog.Hint{}
	}

	var hints []dialog.Hint

	switch {
	case s.workDetail:
		hints = []dialog.Hint{turn, {Key: keyEsc, Desc: "back"}}
	case s.page() == pageTodos:
		hints = []dialog.Hint{turn, {Key: keyEsc, Desc: "close"}}
	default:
		hints = []dialog.Hint{{Key: "↑↓", Desc: "select"}, {Key: "enter", Desc: "view"}, turn, {Key: keyEsc, Desc: "close"}}
	}

	out := hints[:0]

	for _, h := range hints {
		if h.Key != "" {
			out = append(out, h)
		}
	}

	return out
}

// workHintRow is the work card's key row in room cells: always in the order of workHints, dropping the page key and
// then the view key when the row is narrow, never esc.
func (s *session) workHintRow(room int) string {
	return s.fitHints(s.workHints(), room, "page", "view", "select")
}

// fitHints is a key row in room cells that keeps the hints' order: when the row is narrow it drops the hints whose
// descriptions are named, in that order, before it lets the row cut any other.
func (s *session) fitHints(list []dialog.Hint, room int, drops ...string) string {
	whole := 1 << 10 //nolint:mnd // wide enough to keep every hint

	for _, drop := range drops {
		row := strings.TrimPrefix(dialog.HelpLine(s.palette, list, whole), " ")
		if ansi.StringWidth(row) <= room {
			return row
		}

		list = slices.DeleteFunc(slices.Clone(list), func(h dialog.Hint) bool { return h.Desc == drop })
	}

	return strings.TrimPrefix(dialog.HelpLine(s.palette, list, room), " ")
}

// workCard is the page the box shows in the composer's place.
func (s *session) workCard(foot fe.Footer, width int) []string {
	live := s.live.view()
	now := time.Now()
	jobs := s.bgJobs(foot, now)

	switch s.page() {
	case pageAgents:
		runs := liveRuns(live)
		if s.workDetail && s.workSel < len(runs) {
			return s.agentDetails(runs[s.workSel], now, width)
		}

		return s.agentPage(runs, now, width)
	case pageJobs:
		if s.workDetail && s.workSel < len(jobs) {
			return s.jobDetails(jobs[s.workSel], now, width)
		}

		return s.jobPage(jobs, now, width)
	case pageTodos:
		return s.todoPage(live.Tasks, width)
	default:
		return []string{s.palette.Fg(style.TextMuted, "Nothing is running, and there are no to-dos.")}
	}
}

// bgJobs are the running background jobs, each with the time the frontend first saw it; jobs that ended are forgotten.
func (s *session) bgJobs(foot fe.Footer, now time.Time) []bgJob {
	cmds := bgCommands(foot)
	seen := make(map[string]time.Time, len(cmds))
	out := make([]bgJob, 0, len(cmds))

	for i, c := range cmds {
		key := strconv.Itoa(i) + "\x00" + c

		since, ok := s.jobSeen[key]
		if !ok {
			since = now
		}

		seen[key] = since
		out = append(out, bgJob{command: c, since: since})
	}

	s.jobSeen = seen

	return out
}

// pageHead is a page's bold title with a dim line under it, then a blank row, as Claude Code opens its dialogs.
func (s *session) pageHead(title, sub string, width int) []string {
	p := s.palette

	return []string{
		ansi.Truncate(p.Bold(style.Text, title), width, style.Ellipsis),
		ansi.Truncate(p.Fg(style.TextMuted, sub), width, style.Ellipsis),
		"",
	}
}

// pickRows is a list with the cursor on row sel: the focused row filled like the dialogs' rows, at most workListRows
// rows, scrolled to keep the cursor in view, with a dim "↑ 2 more" or "↓ 3 more" where rows are hidden.
func (s *session) pickRows(rows []string, plain []string, sel, width int) []string {
	p := s.palette
	from := max(0, min(sel-workListRows/2, len(rows)-workListRows))
	to := min(len(rows), from+workListRows)
	out := make([]string, 0, to-from+2) //nolint:mnd // the two "more" rows

	if from > 0 {
		out = append(out, p.Fg(style.FgMoreSubtle, "  ↑ "+strconv.Itoa(from)+" more"))
	}

	for i := from; i < to; i++ {
		if i == sel {
			line := style.ListCursor + " " + plain[i]
			line = ansi.Truncate(line, width, style.Ellipsis)
			line += strings.Repeat(" ", max(0, width-ansi.StringWidth(line)))
			out = append(out, p.Fill(style.SelBg, style.SelFg, line))

			continue
		}

		out = append(out, "  "+ansi.Truncate(rows[i], max(0, width-2), style.Ellipsis)) //nolint:mnd // the cursor column
	}

	if to < len(rows) {
		out = append(out, p.Fg(style.FgMoreSubtle, "  ↓ "+strconv.Itoa(len(rows)-to)+" more"))
	}

	return out
}

// agentPage lists the subagents that run: status, kind and task on the left, tool and time on the right.
func (s *session) agentPage(runs []agents.Run, now time.Time, width int) []string {
	p := s.palette
	out := s.pageHead("Subagents", strconv.Itoa(len(runs))+" running", width)
	modeCells := 0

	for _, r := range runs {
		modeCells = max(modeCells, ansi.StringWidth(r.Mode))
	}

	rows := make([]string, len(runs))
	plain := make([]string, len(runs))
	inner := max(0, width-2) //nolint:mnd // the cursor column

	for i, r := range runs {
		spec := style.Status(r.Status)
		gap := strings.Repeat(" ", modeCells-ansi.StringWidth(r.Mode)+2) //nolint:mnd // a gap
		facts := runFacts(r, now)
		left := p.Fg(spec.Token, spec.Glyph) + " " + p.Fg(style.Text, r.Mode) + gap + p.Fg(style.TextMuted, r.Description)
		rows[i] = sidebar.Pad(left, p.Fg(style.FgMoreSubtle, facts), inner)
		plain[i] = ansi.Strip(sidebar.Pad(spec.Glyph+" "+r.Mode+gap+r.Description, facts, inner))
	}

	return append(out, s.pickRows(rows, plain, min(s.workSel, len(runs)-1), width)...)
}

// runFacts is "bash · 3 turns · 6s": the tool a subagent runs, its turns and its time.
func runFacts(r agents.Run, now time.Time) string {
	var facts []string
	if r.Tool != "" {
		facts = append(facts, r.Tool)
	}

	if r.Turns > 0 {
		facts = append(facts, agents.Plural(r.Turns, "turn"))
	}

	return strings.Join(append(facts, format.Duration(r.Elapsed(now))), " · ")
}

// jobPage lists the running background jobs: the command on the left, how long it has run on the right.
func (s *session) jobPage(jobs []bgJob, now time.Time, width int) []string {
	p := s.palette
	out := s.pageHead("Background jobs", strconv.Itoa(len(jobs))+" running", width)
	spec := style.Status("running")
	inner := max(0, width-2) //nolint:mnd // the cursor column

	rows := make([]string, len(jobs))
	plain := make([]string, len(jobs))

	for i, j := range jobs {
		took := format.Duration(now.Sub(j.since))
		left := p.Fg(spec.Token, spec.Glyph) + " " + p.Fg(style.Text, "bash") + "  " + p.Fg(style.TextMuted, j.command)
		rows[i] = sidebar.Pad(left, p.Fg(style.FgMoreSubtle, took), inner)
		plain[i] = sidebar.Pad(spec.Glyph+" bash  "+j.command, took, inner)
	}

	return append(out, s.pickRows(rows, plain, min(s.workSel, len(jobs)-1), width)...)
}

// todoPage is the checklist: ☒ and the text struck through for a finished to-do, ☐ for the rest, the one in progress
// in bold.
func (s *session) todoPage(tasks []sidebar.Task, width int) []string {
	p := s.palette
	out := s.pageHead("To-dos", s.todoDone(sidebar.Live{Tasks: tasks})+" done", width)

	for _, t := range tasks {
		spec := style.Status(t.Status) // the glyphs of the to-do card: ✓ done, ⋯ in progress, ○ pending
		text := p.Fg(style.Text, t.Content)

		switch t.Status {
		case todoCompleted, todoDone:
			text = style.Struck(p.Fg(style.TextMuted, t.Content))
		case todoInProgress:
			text = p.Bold(style.Text, cmp.Or(t.ActiveForm, t.Content))
		default:
		}

		line := p.Fg(spec.Token, spec.Glyph) + " " + text
		out = append(out, ansi.Truncate(line, width, style.Ellipsis))
	}

	return out
}

// field is one "Label    value" row of a details page.
func (s *session) field(label, value string, width int) string {
	p := s.palette
	lead := p.Fg(style.TextMuted, label+strings.Repeat(" ", max(1, fieldCells-ansi.StringWidth(label))))

	return lead + ansi.Truncate(value, max(0, width-fieldCells), style.Ellipsis)
}

// agentDetails is one subagent's page: its status, time, model, tool, turns, tokens and id, then the start of its
// prompt and its error.
func (s *session) agentDetails(r agents.Run, now time.Time, width int) []string {
	p := s.palette
	out := s.pageHead("Subagent · "+r.Mode, r.Description, width)
	spec := style.Status(r.Status)
	text := func(v string) string { return p.Fg(style.Text, v) }

	out = append(out, s.field("Status", p.Fg(spec.Token, spec.Glyph+" "+r.Status), width))
	out = append(out, s.field("Runtime", text(format.Duration(r.Elapsed(now))), width))

	if r.Model != "" {
		model := r.Model
		if r.Thinking != "" && r.Thinking != thinkingOff {
			model += " · " + r.Thinking
		}

		out = append(out, s.field("Model", text(model), width))
	}

	if r.Tool != "" {
		out = append(out, s.field("Tool", text(r.Tool), width))
	}

	if r.Turns > 0 {
		turns := agents.Plural(r.Turns, "turn")
		if r.MaxTurns > 0 {
			turns = strconv.Itoa(r.Turns) + " of " + strconv.Itoa(r.MaxTurns) + " turns"
		}

		out = append(out, s.field("Turns", text(turns), width))
	}

	if r.Tokens > 0 {
		out = append(out, s.field("Tokens", text(format.Tokens(r.Tokens)), width))
	}

	if r.Branch != "" {
		out = append(out, s.field("Branch", text(r.Branch), width))
	}

	out = append(out, s.field("ID", p.Fg(style.TextMuted, r.ID), width))

	if r.Error != "" {
		out = append(out, "", p.Fg(style.Error, "Error"))
		out = append(out, s.wrapped(r.Error, style.Error, width)...)
	}

	if r.Prompt != "" {
		out = append(out, "", p.Fg(style.TextMuted, "Prompt"))
		out = append(out, s.wrapped(r.Prompt, style.Text, width)...)
	}

	return out
}

// jobDetails is one background job's page: its status, how long it has run and its whole command.
func (s *session) jobDetails(j bgJob, now time.Time, width int) []string {
	p := s.palette
	out := s.pageHead("Background job", "bash", width)
	spec := style.Status("running")

	out = append(out, s.field("Status", p.Fg(spec.Token, spec.Glyph+" running"), width))
	out = append(out, s.field("Runtime", p.Fg(style.Text, format.Duration(now.Sub(j.since))), width))
	out = append(out, "", p.Fg(style.TextMuted, "Command"))

	return append(out, s.wrapped(j.command, style.Text, width)...)
}

// wrapped is text wrapped to width in the token, at most promptRows rows, the last cut with an ellipsis.
func (s *session) wrapped(text string, token style.Token, width int) []string {
	room := max(1, width-2) //nolint:mnd // indent
	lines := strings.Split(ansi.Wrap(strings.Join(strings.Fields(text), " "), room, " "), "\n")

	cut := len(lines) > promptRows
	if cut {
		lines = lines[:promptRows]
	}

	out := make([]string, len(lines))
	for i, l := range lines {
		if cut && i == len(lines)-1 {
			l = ansi.Truncate(l, max(0, width-3), "") + style.Ellipsis //nolint:mnd // the indent and the ellipsis
		}

		out[i] = "  " + s.palette.Fg(token, l)
	}

	return out
}
