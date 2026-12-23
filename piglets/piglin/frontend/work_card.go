package frontend

import (
	"slices"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/keybinds"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/livefile"
	"github.com/8-six/piglin/frontend/style"
)

// workClick handles a click on the card's border.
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

// openPage shows the page with its cursor on the first item; the to-dos open around the one in progress.
func (s *session) openPage(name string) {
	s.workOpen, s.workPage, s.workSel, s.workTop, s.workDetail = true, name, 0, 0, false

	if name == pageTodos {
		at := slices.IndexFunc(s.live.view().Tasks, func(t livefile.Task) bool { return t.Status == todoInProgress })
		s.workTop = max(0, at-s.workRoom()/2)
	}
}

// openTodos shows the to-dos page, or says that there is no list.
func (s *session) openTodos() {
	s.refreshLive()

	if len(s.live.view().Tasks) == 0 {
		s.showLevelToast("No list yet: the agent writes one for work with several steps", fe.ToastInfo)

		return
	}

	s.openPage(pageTodos)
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
		return len(s.live.view().Agents.Runs)
	case pageJobs:
		return len(s.live.view().Jobs)
	case pageTodos:
		return len(s.live.view().Tasks)
	default:
		return 0
	}
}

// workKey handles alt+w, ctrl+shift+w and the card's keys.
//
//nolint:cyclop // one branch per key of the work pages
func (s *session) workKey(input string) bool {
	k, ok := keys.Parse(input)
	if !ok || k.Release || keys.IsTerminalReply(input) {
		return false
	}

	if s.workOpen && s.moveWork(k) {
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	switch {
	case togglesWork(k):
		s.toggleWork()
	case !s.workOpen:
		return false
	case k.Name == keys.Escape && s.workDetail:
		s.workDetail = false
	case closesWork(k), s.page() == pageTodos && keybinds.OpensTodo(input):
		s.workOpen = false
	case k.Name == keys.Enter && !s.workScrolls() && s.pageItems() > 0:
		s.openDetail()
	case k.Plain() && k.Text == "x" && s.stopCommand() != "":
		s.stopWork()
	case k.Name == keys.Right, k.Name == keys.Tab && !k.Shift:
		s.turnPage(1)
	case k.Name == keys.Left, k.Name == keys.Tab && k.Shift:
		s.turnPage(-1)
	default: // the key goes on to the composer, which shows again
		s.workOpen = false
		_ = s.paint() // a failed repaint is retried by the next one

		return false
	}

	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// togglesWork reports alt+w and ctrl+shift+w.
func togglesWork(k keys.Key) bool {
	return k.Name == keys.Text && strings.EqualFold(k.Text, "w") && (k.Alt && !k.Ctrl || k.Ctrl && k.Shift && !k.Alt)
}

// closesWork reports the keys that close every overlay, and ctrl+d, which must not quit from a page.
func closesWork(k keys.Key) bool {
	return k.Name == keys.Escape || k.Plain() && k.Text == "q" || k.Char("c") || k.Char("d")
}

// workHints are the keys of the active page, shown on the top border.
func (s *session) workHints() []dialog.Hint {
	turn := dialog.Hint{Key: "←→", Desc: "page"}
	if len(s.workPages()) < 2 { //nolint:mnd // one page has nowhere to turn
		turn = dialog.Hint{}
	}

	scroll := dialog.Hint{Key: "↑↓", Desc: "scroll"}
	if s.workRows <= s.workShown {
		scroll = dialog.Hint{}
	}

	stop := dialog.Hint{Key: "x", Desc: "stop"}
	if s.stopCommand() == "" {
		stop = dialog.Hint{}
	}

	var hints []dialog.Hint

	switch {
	case s.workDetail:
		hints = []dialog.Hint{scroll, stop, turn, {Key: keyEsc, Desc: "back"}}
	case s.pageItems() == 0:
		hints = []dialog.Hint{turn, dialog.HintClose}
	case s.page() == pageTodos:
		hints = []dialog.Hint{scroll, turn, dialog.HintClose}
	default:
		hints = []dialog.Hint{{Key: "↑↓", Desc: "select"}, {Key: "enter", Desc: "view"}, stop, turn, dialog.HintClose}
	}

	out := hints[:0]

	for _, h := range hints {
		if h.Key != "" {
			out = append(out, h)
		}
	}

	return out
}

// workHintRow is the card's key row; esc is never dropped.
func (s *session) workHintRow(room int) string {
	return s.fitHints(s.workHints(), room, "page", "view", "select", "scroll", "stop")
}

// fitHints drops the named hints first when narrow.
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
func (s *session) workCard(width int) []string {
	live := s.live.view()
	now := time.Now()

	switch s.page() {
	case pageAgents:
		if r, ok := s.shownRun(); ok && s.workDetail {
			return s.detailRows(s.agentDetails(r, now, width))
		}

		return s.agentPage(live, now, width)
	case pageJobs:
		if j, ok := s.shownJob(); ok && s.workDetail {
			return s.detailRows(s.jobDetails(j, now, width))
		}

		return s.jobPage(live.Jobs, now, width)
	case pageTodos:
		return s.todoPage(live.Tasks, width)
	default:
		return []string{s.palette.Fg(style.TextMuted, "Nothing is running, and there are no to-dos.")}
	}
}
