package frontend

// The mixed look, picked with TRUFFLE_STYLE=mix: Truffle's chat and three-row composer, with the subagents, background
// jobs and to-dos in a compact strip above it and Pi's rules around it. A prototype, not part of the shipped frontend.

import (
	"cmp"
	"strconv"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/agents"
	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/layout"
	"github.com/8-six/truffle/frontend/modelpicker"
	"github.com/8-six/truffle/frontend/sidebar"
	"github.com/8-six/truffle/frontend/style"
	"github.com/8-six/truffle/frontend/working"
)

const (
	mixLabelCells = 7      // "agents " and the other labels, so the rows line up
	bgStatusLead  = "bg: " // the status pig-background sets while background jobs run
)

// mixStrip is one row for each kind of work going on: the live subagents, the background jobs and the to-dos.
func (s *session) mixStrip(foot fe.Footer, width int) []string {
	p := s.palette
	live := s.live.view()
	now := time.Now()

	var rows []string

	add := func(spec style.StatusSpec, label, text string) {
		lead := p.Fg(spec.Token, spec.Glyph) + " " + p.Fg(style.TextMuted, label) +
			strings.Repeat(" ", max(1, mixLabelCells-ansi.StringWidth(label)))
		rows = append(rows, ansi.Truncate(lead+text, width, style.Ellipsis))
	}

	if runs := liveRuns(live); len(runs) > 0 {
		add(style.Status("running"), "agents", s.mixRuns(runs, now, width-2-mixLabelCells))
	}

	if jobs := bgJobs(foot); jobs != "" {
		add(style.Status("running"), "bg", p.Fg(style.Text, jobs))
	}

	if text := s.mixTodo(live); text != "" {
		add(todoSpec(live), "to-do", text)
	}

	return rows
}

func liveRuns(live sidebar.Live) []agents.Run {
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

// mixRuns is "general Check the auth… 5s · research Look up… 11s", with "+2" for the runs that do not fit in room.
func (s *session) mixRuns(runs []agents.Run, now time.Time, room int) string {
	p := s.palette
	sep := p.Fg(style.FgMoreSubtle, " · ")
	each := max(12, room/len(runs)-3) //nolint:mnd // the separator and a little slack

	var parts []string

	used := 0

	for i, r := range runs {
		took := " " + format.Duration(r.Elapsed(now))
		if r.Background {
			took += " bg"
		}

		room := max(4, each-ansi.StringWidth(r.Mode+took)-1) //nolint:mnd // a few letters at least
		desc := ansi.Truncate(r.Description, room, style.Ellipsis)
		part := p.Fg(style.Primary, r.Mode) + " " + p.Fg(style.Text, desc) + p.Fg(style.FgMoreSubtle, took)
		cells := ansi.StringWidth(part) + 3 //nolint:mnd // the separator

		if used+cells > room && i > 0 {
			parts = append(parts, p.Fg(style.TextMuted, "+"+strconv.Itoa(len(runs)-i)))

			break
		}

		parts = append(parts, part)
		used += cells
	}

	return strings.Join(parts, sep)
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

// mixTodo is "1/4 Finding why the session cookie expires early": the count, then the to-do in progress or the next one.
func (s *session) mixTodo(live sidebar.Live) string {
	if len(live.Tasks) == 0 {
		return ""
	}

	p := s.palette
	done, current, next := 0, "", ""

	for _, t := range live.Tasks {
		switch t.Status {
		case todoCompleted, todoDone:
			done++
		case todoInProgress:
			if current == "" {
				current = cmp.Or(t.ActiveForm, t.Content)
			}
		default:
			if next == "" {
				next = t.Content
			}
		}
	}

	text := p.Fg(style.TextMuted, strconv.Itoa(done)+"/"+strconv.Itoa(len(live.Tasks)))

	if shown := cmp.Or(current, next); shown != "" {
		text += " " + p.Fg(style.Text, shown)
	}

	return text
}

// todoSpec is the to-do row's glyph: running while one is in progress, done when all are, pending otherwise.
func todoSpec(live sidebar.Live) style.StatusSpec {
	all := true

	for _, t := range live.Tasks {
		if t.Status == todoInProgress {
			return style.Status(todoInProgress)
		}

		if t.Status != todoCompleted && t.Status != todoDone {
			all = false
		}
	}

	if all {
		return style.Status(todoDone)
	}

	return style.Status("pending")
}

// putMix draws the strip, then a rule naming the mode above the composer and a rule naming the folder below it.
func (s *session) putMix(v variantGeo, foot fe.Footer, put func(layout.Rect, []string, bool)) {
	p := s.palette
	live := s.live.view()
	e := v.area
	c := v.composer

	if n := len(v.activity); n > 0 {
		put(layout.Rect{X: e.X, Y: e.Y, W: e.W, H: n}, v.activity, false)
	}

	mode := p.Fg(style.TextMuted, "mode ") + p.Fg(style.Accent, sidebar.Mode(live))
	put(layout.Rect{X: e.X, Y: c.Y - 1, W: e.W, H: 1}, []string{mixRule(p, e.W, mode)}, false)

	where := sidebar.Where(p, foot, live, e.W/2) //nolint:mnd // half the row
	put(layout.Rect{X: e.X, Y: c.Bottom(), W: e.W, H: 1}, []string{mixRule(p, e.W, where)}, false)
}

// mixRule is a full-width rule with right near its end: "────────── right ──".
func mixRule(p style.Palette, width int, right string) string {
	right = ansi.Truncate(right, max(0, width-8), style.Ellipsis) //nolint:mnd // room for the rule's ends
	fill := max(0, width-ansi.StringWidth(right)-4)               //nolint:mnd // " " around right and "──"

	return p.Fg(style.Separator, strings.Repeat("─", fill)) + " " + right + " " + p.Fg(style.Separator, "──")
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
func runStatuses(live sidebar.Live) map[string]string {
	if live.Agents == nil {
		return nil
	}

	out := make(map[string]string, len(live.Agents.Runs))
	for _, r := range live.Agents.Runs {
		out[r.ID] = r.Status
	}

	return out
}

// spinner is the glyph of running work: in the mixed look the running glyph of the status rule, "⋯", its colour
// moving between the info colour and a quieter one with the tick; else the shipped block bar.
func (s *session) spinner() string {
	if !style.Mix {
		return working.Spinner(s.palette, s.live.cfg.Animation(), s.tick)
	}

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

// groupGap is the blank row the mixed look keeps before a list's section label, as the keys dialog does; none before
// the first label, and none in the shipped look.
func groupGap(rows []modelpicker.Entry) []modelpicker.Entry {
	if !style.Mix || len(rows) == 0 {
		return nil
	}

	return []modelpicker.Entry{{Header: true}}
}
