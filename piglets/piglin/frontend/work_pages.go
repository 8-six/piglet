package frontend

import (
	"strconv"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/agents"
	"github.com/8-six/piglin/frontend/chat"
	"github.com/8-six/piglin/frontend/format"
	"github.com/8-six/piglin/frontend/jobs"
	"github.com/8-six/piglin/frontend/livefile"
	"github.com/8-six/piglin/frontend/style"
)

// pageHead is a page's bold title with a dim line under it, then a blank row, as Claude Code opens its dialogs.
func (s *session) pageHead(title, sub string, width int) []string {
	p := s.palette

	return []string{
		ansi.Truncate(p.Bold(style.Text, title), width, style.Ellipsis),
		ansi.Truncate(p.Fg(style.TextMuted, sub), width, style.Ellipsis),
		"",
	}
}

// pickRows is a scrolled list with "↑ n more" markers.
func (s *session) pickRows(rows []string, plain []string, sel, width int) []string {
	p := s.palette
	room := s.workRoom()
	from := max(0, min(sel-room/2, len(rows)-room))
	to := min(len(rows), from+room)
	out := make([]string, 0, to-from+2) //nolint:mnd // the two "more" rows

	if from > 0 {
		out = append(out, s.moreRow(style.ArrowUp, from))
	}

	for i := from; i < to; i++ {
		if i == sel {
			line := icon.Cursor.Lead() + plain[i]
			line = ansi.Truncate(line, width, style.Ellipsis)
			line += strings.Repeat(" ", max(0, width-ansi.StringWidth(line)))
			out = append(out, p.Fill(style.SelBg, style.SelFg, line))

			continue
		}

		out = append(out, "  "+ansi.Truncate(rows[i], max(0, width-2), style.Ellipsis)) //nolint:mnd // the cursor column
	}

	if to < len(rows) {
		out = append(out, s.moreRow(style.ArrowDown, len(rows)-to))
	}

	return out
}

// workRow is one row of a list page: a glyph and a name in the item's colours, what it does, and its figures.
type workRow struct{ status, name, text, facts string }

// listPage lists the items under their heading, the cursor's row filled.
func (s *session) listPage(title string, running int, items []workRow, width int) []string {
	p := s.palette
	count := strconv.Itoa(running) + " running"

	if ended := len(items) - running; ended > 0 {
		count += " · " + strconv.Itoa(ended) + " ended"
	}

	nameCells := 0
	for _, r := range items {
		nameCells = max(nameCells, ansi.StringWidth(r.name))
	}

	rows := make([]string, len(items))
	plain := make([]string, len(items))
	inner := max(0, width-2) //nolint:mnd // the cursor column

	for i, r := range items {
		spec := style.Status(r.status)
		name := r.name + strings.Repeat(" ", nameCells-ansi.StringWidth(r.name)+2) //nolint:mnd // a gap
		left := p.Fg(spec.Token, spec.Glyph) + " " + p.Fg(style.Text, name) + p.Fg(style.TextMuted, r.text)
		rows[i] = livefile.Pad(left, p.Fg(style.FgMoreSubtle, r.facts), inner)
		plain[i] = ansi.Strip(livefile.Pad(spec.Glyph+" "+name+r.text, r.facts, inner))
	}

	return append(s.pageHead(title, count, width), s.pickRows(rows, plain, min(s.workSel, len(items)-1), width)...)
}

// agentPage lists the subagent runs, newest first.
func (s *session) agentPage(live livefile.Live, now time.Time, width int) []string {
	items := make([]workRow, len(live.Agents.Runs))
	for i, r := range live.Agents.Runs {
		items[i] = workRow{r.Status, r.Mode, r.Description, runFacts(r, now)}
	}

	return s.listPage("Subagents", live.Agents.Active(), items, width)
}

// runFacts is "bash · 3 turns · 6s": the tool a subagent runs or how it ended, its turns and its time.
func runFacts(r agents.Run, now time.Time) string {
	var facts []string

	switch {
	case !r.Live():
		facts = append(facts, r.Status)
	case r.Tool != "":
		facts = append(facts, r.Tool)
	default:
	}

	if r.Turns > 0 {
		facts = append(facts, rowtext.Plural(r.Turns, "turn"))
	}

	return strings.Join(append(facts, format.Duration(r.Elapsed(now))), " · ")
}

// jobPage lists the background jobs, newest first: the command, how it ended and its time.
func (s *session) jobPage(list []jobs.Job, now time.Time, width int) []string {
	items := make([]workRow, len(list))

	for i, j := range list {
		facts := format.Duration(j.Elapsed(now))
		if !j.Live() {
			facts = jobOutcome(j) + " · " + facts
		}

		items[i] = workRow{j.Status(), "bash", j.Line(), facts}
	}

	return s.listPage("Background jobs", jobs.Running(list), items, width)
}

// jobOutcome is a job's status, with the exit code of one that failed.
func jobOutcome(j jobs.Job) string {
	if j.Status() == agents.Failed {
		return "exit " + strconv.Itoa(j.Exit)
	}

	return j.Status()
}

// todoPage is the to-do checklist, with the boxes the chat card draws.
func (s *session) todoPage(tasks []livefile.Task, width int) []string {
	p := s.palette
	out := s.pageHead("To-dos", s.todoDone(livefile.Live{Tasks: tasks})+" done", width)

	rows := make([]string, len(tasks))

	for i, t := range tasks {
		rows[i] = ansi.Truncate(chat.TodoRow(p, t.Status, t.Content, t.ActiveForm), width, style.Ellipsis)
	}

	return append(out, s.scrollRows(rows, s.workRoom())...)
}
