package frontend

import (
	"cmp"
	"strconv"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/agents"
	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/livefile"
	"github.com/8-six/truffle/frontend/style"
)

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
		rows[i] = livefile.Pad(left, p.Fg(style.FgMoreSubtle, facts), inner)
		plain[i] = ansi.Strip(livefile.Pad(spec.Glyph+" "+r.Mode+gap+r.Description, facts, inner))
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
		rows[i] = livefile.Pad(left, p.Fg(style.FgMoreSubtle, took), inner)
		plain[i] = livefile.Pad(spec.Glyph+" bash  "+j.command, took, inner)
	}

	return append(out, s.pickRows(rows, plain, min(s.workSel, len(jobs)-1), width)...)
}

// todoPage is the checklist: ☒ and the text struck through for a finished to-do, ☐ for the rest, the one in progress
// in bold.
func (s *session) todoPage(tasks []livefile.Task, width int) []string {
	p := s.palette
	out := s.pageHead("To-dos", s.todoDone(livefile.Live{Tasks: tasks})+" done", width)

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
