package sidebar

import (
	"strconv"
	"time"

	"github.com/8-six/pig-crush/frontend/agents"
	"github.com/8-six/pig-crush/frontend/checkpoints"
	"github.com/8-six/pig-crush/frontend/style"
)

// reportSections adds the sections of the extensions that publish a report: checkpoints, agents, then Claude Code. add
// draws one.
func (b *built) reportSections(p style.Palette, in Input, width int, add func(string, []string, bool)) {
	if in.Live.Checkpoints.Shown() {
		b.cpTop = len(b.lines) + 2 //nolint:mnd // the header and a blank row
		rows := checkpointRows(p, in.Live.Checkpoints, in.Now, width, in.HoverCheckpoints)
		b.cpRows = len(rows)

		add(titleCheckpoints, rows, true)
	}

	if in.Live.Agents.Shown() {
		b.agTop = len(b.lines) + 2 //nolint:mnd // the header and a blank row
		rows := agentRows(p, in.Live.Agents, in.Now, width, in.HoverAgents)
		b.agRows = len(rows)

		add(titleAgents, rows, true)
	}

	if in.Live.Claude != nil {
		add(titleClaude, claudeRows(p, in.Live.Claude, width), true)
	}
}

// latestCheckpoints is how many of the newest checkpoints the sidebar lists under its summary line.
const latestCheckpoints = 3

// checkpointRows is the summary line, then the newest checkpoints as "#id prompt" with their files and age. hot lights
// them while the pointer is over the block, which opens the Checkpoints overlay.
func checkpointRows(p style.Palette, d *checkpoints.Data, now time.Time, width int, hot bool) []string {
	latest := d.Checkpoints[:min(len(d.Checkpoints), latestCheckpoints)]
	rows := make([]string, 0, 1+len(latest))
	rows = append(rows, row{title: d.Summary(), hot: hot}.render(p, width))

	for _, cp := range latest {
		desc := checkpoints.Plural(len(cp.Files), "file")
		if age := checkpoints.Age(cp.Time, now); age != "" {
			desc += " " + style.DetailSeparator + " " + age
		}

		icon := p.Fg(style.Success, style.StatusDot)
		title := "#" + strconv.Itoa(cp.ID) + " " + cp.Label
		rows = append(rows, row{icon: icon, title: title, desc: desc, hot: hot}.render(p, width))
	}

	return rows
}

// latestRuns is how many of the newest runs the sidebar lists under its summary line.
const latestRuns = 3

// agentRows is the summary line, then the newest runs as "id task" with their time and tokens. hot lights them while
// the pointer is over the block, which opens the Agents overlay.
func agentRows(p style.Palette, d *agents.Data, now time.Time, width int, hot bool) []string {
	latest := d.Runs[:min(len(d.Runs), latestRuns)]
	rows := make([]string, 0, 1+len(latest))
	rows = append(rows, row{title: d.Summary(), hot: hot}.render(p, width))

	for _, r := range latest {
		token := style.FgMostSubtle

		switch r.Status {
		case agents.Running:
			token = style.Info
		case agents.Done:
			token = style.Success
		case agents.Failed:
			token = style.Error
		case agents.Queued:
			token = style.Warning
		default:
		}

		desc := agents.Duration(r.Elapsed(now))
		if tokens := agents.Tokens(r.Tokens); tokens != "" {
			desc = tokens + " " + style.DetailSeparator + " " + desc
		}

		rows = append(rows, row{
			icon: p.Fg(token, style.StatusDot), title: r.ID + " " + r.Description, desc: desc, hot: hot,
		}.render(p, width))
	}

	return rows
}
