package chat

// The card of a command the user ran with "!", which PiG reports as finished lines between two rules.

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// shellRun is a "!" command as its lines tell it.
type shellRun struct {
	command string
	output  []string
	state   cardState
	word    string // how it went, "" when it worked
}

// parseShellRun reads PiG's bash block: a rule, "$ command", the output, its state and a rule.
func parseShellRun(lines []string) (shellRun, bool) {
	rows := make([]string, 0, len(lines))
	for _, line := range lines {
		rows = append(rows, strings.TrimRight(ansi.Strip(line), " "))
	}

	rows = trimBlank(rows)

	const frame = 3 // the two rules and the command

	if len(rows) < frame || !isRule(rows[0]) || !isRule(rows[len(rows)-1]) {
		return shellRun{}, false
	}

	command, ok := strings.CutPrefix(strings.TrimSpace(rows[1]), "$ ")
	if !ok {
		return shellRun{}, false
	}

	run := shellRun{command: command, state: stateDone}

	for _, row := range rows[2 : len(rows)-1] {
		run.read(row)
	}

	run.output = trimBlank(run.output)

	return run, true
}

// read takes one row between the command and the closing rule: the state PiG writes, or output.
func (r *shellRun) read(row string) {
	text := strings.TrimSpace(row)

	switch {
	case strings.Contains(text, "Running... ("):
		r.state, r.word = stateRunning, "running"
	case strings.HasPrefix(text, "(exit ") && strings.HasSuffix(text, ")"):
		r.state, r.word = stateFailed, strings.Trim(text, "()")
	case text == "(cancelled)":
		r.state, r.word = stateWarned, wordCancelled
	default:
		r.output = append(r.output, strings.TrimPrefix(row, " "))
	}
}

// trimBlank drops the empty rows around the output.
func trimBlank(rows []string) []string {
	for len(rows) > 0 && rows[0] == "" {
		rows = rows[1:]
	}

	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}

	return rows
}

func isRule(row string) bool {
	return row != "" && strings.Trim(row, style.FrameHorizontal) == ""
}

// mixShell draws the run as a bash card: the command and how it went on the rail, then the end of its output.
func (c *Chat) mixShell(run shellRun, width int) []string {
	p := c.palette
	f := cardFrame{p: p, state: run.state, width: width}
	head := p.Bold(style.ToolTitle, toolBash) + "  " + p.Fg(style.TextMuted, "$ ")
	tail := ""

	if run.word != "" {
		tail = "  " + p.Fg(f.rail(), run.word) // the word takes the rail's colour
	}

	room := max(0, f.inner()-ansi.StringWidth(head)-ansi.StringWidth(tail))
	out := []string{f.row(head + p.Fg(style.Text, ansi.Truncate(run.command, room, style.Ellipsis)) + tail)}

	body, hidden := collapseTail(run.output, limit(c.toolRows))
	if hidden > 0 {
		out = append(out, f.row(p.Fg(style.TextSubtle, hiddenHint(hidden))))
	}

	for _, row := range body {
		for piece := range strings.SplitSeq(ansi.Wrap(row, f.inner(), ""), "\n") {
			out = append(out, f.row(p.Fg(style.ToolOutput, piece)))
		}
	}

	return out
}
