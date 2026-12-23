package agents

import (
	"github.com/8-six/piglin/extensions/pig-kit/cards"
	"github.com/8-six/piglin/extensions/pig-kit/reportscreen"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// open shows the modes and runs. The piglin frontend knows the screen by its title and shows its own instead.
func (a *agents) open(ctx sdk.Context) error {
	if !ctx.HasUI() {
		return nil
	}

	a.publish()

	p := cards.Painter(ctx)

	return reportscreen.Open(ctx, "Agents", p, screenRows(p, a.report()))
}

// screenRows are the modes, the active one marked, and under them the runs.
func screenRows(p rowtext.Paint, r Report) []string {
	rows := make([]string, 0, len(r.Modes)+len(r.Runs)+3) //nolint:mnd // the headings and the gap

	rows = append(rows, rowtext.Heading(p, "Modes", reportscreen.Width))

	for _, m := range r.Modes {
		name := p.Do(rowtext.TokenText, m.Name)
		if m.Active {
			name = p.Do(rowtext.TokenAccent, m.Name)
		}

		rows = append(rows, rowtext.Cut(name+"  "+p.Do(rowtext.TokenMuted, m.Description), reportscreen.Width))
	}

	if len(r.Runs) == 0 {
		return rows
	}

	rows = append(rows, "", rowtext.Heading(p, "Subagents", reportscreen.Width))

	for _, run := range r.Runs {
		rows = append(rows, rowtext.Cut(p.Do(rowtext.TokenText, run.ID+"  "+run.Mode)+"  "+
			p.Do(rowtext.TokenMuted, run.Status+"  "+run.Description), reportscreen.Width))
	}

	return rows
}
