package frontend

// The work around the composer: the subagents, background jobs and to-dos the box counts on its border, and the
// statuses and spinner the composer shows.

import (
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/agents"
	"github.com/8-six/truffle/frontend/livefile"
	"github.com/8-six/truffle/frontend/modelpicker"
	"github.com/8-six/truffle/frontend/style"
	"github.com/8-six/truffle/frontend/working"
)

const (
	mixLabelCells = 7      // "agents " and the other labels, so the rows line up
	bgStatusLead  = "bg: " // the status pig-background sets while background jobs run
)

func liveRuns(live livefile.Live) []agents.Run {
	if live.Agents == nil {
		return nil
	}

	var out []agents.Run

	for _, r := range live.Agents.Runs {
		if r.Live() {
			out = append(out, r)
		}
	}

	return out
}

// bgJobs is the text of pig-background's status line without its lead, "" when no job runs in the background.
func bgJobs(foot fe.Footer) string {
	for _, status := range foot.ExtensionStatuses {
		if rest, ok := strings.CutPrefix(ansi.Strip(status), bgStatusLead); ok {
			return rest
		}
	}

	return ""
}

// mixStatuses drops the statuses the strip and the rules already show: the background jobs and the mode.
func mixStatuses(statuses []string) []string {
	out := make([]string, 0, len(statuses))

	for _, status := range statuses {
		plain := ansi.Strip(status)
		if strings.HasPrefix(plain, bgStatusLead) || strings.HasPrefix(plain, "mode: ") {
			continue
		}

		out = append(out, status)
	}

	return out
}

// trimBlankRows drops the empty rows above and below the composer: the rules frame it, so the gaps only push it apart.
func (s *session) trimBlankRows(rows []string) []string {
	blank := func(row string) bool { return strings.TrimSpace(ansi.Strip(row)) == "" }

	for len(rows) > 0 && blank(rows[0]) && s.editorRow > 0 {
		rows = rows[1:]
		s.editorRow--
	}

	for len(rows) > 0 && blank(rows[len(rows)-1]) && len(rows)-1 > s.editorRow {
		rows = rows[:len(rows)-1]
	}

	return rows
}

// runStatuses is the status of every subagent by id, for the cards that started them.
func runStatuses(live livefile.Live) map[string]string {
	if live.Agents == nil {
		return nil
	}

	out := make(map[string]string, len(live.Agents.Runs))
	for _, r := range live.Agents.Runs {
		out[r.ID] = r.Status
	}

	return out
}

// spinner is the glyph of running work: the running glyph of the status rule, "⋯", its colour
// moving between the info colour and a quieter one with the tick; else the shipped block bar.
func (s *session) spinner() string {
	spec := style.Status("running")
	if !working.Animated(s.live.cfg.Animation()) {
		return s.palette.Fg(spec.Token, spec.Glyph)
	}

	const steps = 6

	at := s.tick % (2 * steps) //nolint:mnd // up and back down
	if at > steps {
		at = 2*steps - at //nolint:mnd // the way back
	}

	return s.palette.Mix(spec.Token, style.FgSubtle, at*100/steps, spec.Glyph)
}

// groupGap is the blank row kept before a list's section label, as the keys dialog does; none before
// the first label, and none in the shipped look.
func groupGap(rows []modelpicker.Entry) []modelpicker.Entry {
	if len(rows) == 0 {
		return nil
	}

	return []modelpicker.Entry{{Header: true}}
}
