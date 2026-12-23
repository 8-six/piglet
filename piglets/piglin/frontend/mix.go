package frontend

// Subagents, jobs and to-dos around the composer.

import (
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/agents"
	"github.com/8-six/piglin/frontend/corestate"
	"github.com/8-six/piglin/frontend/modelpicker"
	"github.com/8-six/piglin/frontend/style"
	"github.com/8-six/piglin/frontend/working"
)

const (
	mixLabelCells = 7      // "agents " and the other labels, so the rows line up
	bgStatusLead  = "bg: " // the status pig-durable sets while background jobs run
)

func liveRuns(live corestate.Live) []agents.Run {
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

// bgJobs is the text of pig-durable's status line without its lead, "" when no job runs in the background.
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

// workStatuses is the status of every subagent and job by ID, for the cards that started them.
func workStatuses(live corestate.Live) map[string]string {
	out := make(map[string]string, len(live.Jobs))
	for _, j := range live.Jobs {
		out[j.ID] = jobOutcome(j)
	}

	if live.Agents != nil {
		for _, r := range live.Agents.Runs {
			out[r.ID] = r.Status
		}
	}

	return out
}

// spinner is the glyph of running work.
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

// groupGap adds a blank row before each section label.
func groupGap(rows []modelpicker.Entry) []modelpicker.Entry {
	if len(rows) == 0 {
		return nil
	}

	return []modelpicker.Entry{{Header: true}}
}
