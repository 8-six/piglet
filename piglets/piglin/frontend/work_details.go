package frontend

// The page of one subagent or background job.

import (
	"strconv"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/8-six/piglin/extensions/pig-kit/termtext"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/agents"
	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/format"
	"github.com/8-six/piglin/frontend/jobs"
	"github.com/8-six/piglin/frontend/style"
	"github.com/8-six/piglin/frontend/truncate"
)

// field is one "Label    value" row of a details page.
func (s *session) field(label, value string, width int) string {
	p := s.palette
	lead := p.Fg(style.TextMuted, label+strings.Repeat(" ", max(1, fieldCells-ansi.StringWidth(label))))

	return lead + ansi.Truncate(value, max(0, width-fieldCells), style.Ellipsis)
}

// agentDetails is one subagent's page.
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
		turns := rowtext.Plural(r.Turns, "turn")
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
		out = append(out, "", p.Fg(style.Danger, "Error"))
		out = append(out, s.section(r.Error, style.Danger, width)...)
	}

	if r.Report != "" {
		out = append(out, "", p.Fg(style.TextMuted, "Report"))
		out = append(out, s.section(r.Report, style.Text, width)...)
	}

	if r.Prompt != "" {
		out = append(out, "", p.Fg(style.TextMuted, "Prompt"))
		out = append(out, s.section(r.Prompt, style.Text, width)...)
	}

	return out
}

// jobDetails is one background job's page: how it goes, its log, the end of its output and its whole command.
func (s *session) jobDetails(j jobs.Job, now time.Time, width int) []string {
	p := s.palette
	out := s.pageHead("Background job", j.Line(), width)
	spec := style.Status(j.Status())
	status := spec.Glyph + " " + jobOutcome(j) + " · " + format.Duration(j.Elapsed(now))

	out = append(out, s.field("Status", p.Fg(spec.Token, status), width))
	out = append(out, s.field("Log", p.Fg(style.TextMuted, truncate.Path(j.Log, max(1, width-fieldCells))), width))
	out = append(out, "", p.Fg(style.TextMuted, "Output"))

	tail := jobs.Tail(j.Log, max(workListRows, s.detailRoom())-jobHeadRows)
	if len(tail) == 0 {
		tail = []string{"Nothing yet."}
		if !j.Live() {
			tail = []string{"It wrote nothing."}
		}
	}

	for _, line := range tail {
		out = append(out, "  "+p.Fg(style.Text, ansi.Truncate(line, max(0, width-2), style.Ellipsis))) //nolint:mnd // indent
	}

	if ansi.StringWidth(j.Line()) <= width { // the heading shows it whole
		return out
	}

	out = append(out, "", p.Fg(style.TextMuted, "Command"))

	return append(out, s.section(j.Command, style.Text, width)...)
}

// jobHeadRows are the rows of a job's page between its heading and its output.
const jobHeadRows = 4

// section is text as it is, wrapped to width under its label.
func (s *session) section(text string, token style.Token, width int) []string {
	room := max(1, width-2) //nolint:mnd // indent

	return prefixRows(dialog.Wrap(s.palette, token, termtext.Plain(text), room), "  ")
}

func prefixRows(rows []string, prefix string) []string {
	for i := range rows {
		rows[i] = prefix + rows[i]
	}

	return rows
}
