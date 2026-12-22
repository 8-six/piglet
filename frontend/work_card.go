package frontend

import (
	"slices"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/style"
)

// workClick acts on a click on the border: the ▸ toggles the card, a count opens its page or, when that page is the
// one showing, closes the card.
func (s *session) workClick(name string) {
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

// workHints are the keys of the active page, shown on the top border.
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
