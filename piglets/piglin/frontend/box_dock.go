package frontend

// A docked dialog in the composer's box.

import (
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/style"
)

// liftHints takes a docked component's key rows, those after its last blank row, for the top border.
func liftHints(lines []string) (body []string, keys []dialog.Hint) {
	last := len(lines) - 1
	for last >= 0 && strings.TrimSpace(ansi.Strip(lines[last])) != "" {
		last--
	}

	if last < 1 || last == len(lines)-1 {
		return lines, nil
	}

	pairs := make([]string, 0, len(lines)-last)
	for _, line := range lines[last+1:] {
		pairs = append(pairs, strings.TrimSpace(ansi.Strip(line)))
	}

	joined := strings.ReplaceAll(strings.Join(pairs, hintSep), " "+style.Bullet+" ", hintSep)
	if !strings.Contains(joined, hintSep) {
		return lines, nil
	}

	for pair := range strings.SplitSeq(joined, hintSep) {
		key, desc, _ := strings.Cut(pair, " ")
		keys = append(keys, dialog.Hint{Key: key, Desc: desc})
	}

	return lines[:last], keys
}

// hintSep parts the keys of a component's key row.
const hintSep = " " + style.DetailSeparator + " "

// boxDocked is a docked component as the box layout draws it: its keys move to the top border.
func (s *session) boxDocked(o fe.Overlay) fe.Overlay {
	o.Lines, s.dockHints = liftHints(o.Lines)

	return o
}

// floatingOpen reports a dialog floating over the chat.
//
//nolint:cyclop // one branch per page of the floating card
func (s *session) floatingOpen() bool {
	if s.viewerOpen() || s.choose.open || s.localSettings {
		return true
	}

	for _, e := range s.dock {
		if n, ok := e.node.(fe.Selector); ok && dialog.IsPermission(n) {
			continue // drawn in the composer's place
		}

		if isPickerEntry(e) && !s.drawsNative(e.id) {
			return true
		}
	}

	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok && !isDocked(o) && !s.hidesReport(e.id) {
			return true
		}
	}

	return false
}

// boxDockGap is the blank row the box layout keeps between the chat and a docked dialog, as it does above the box.
func boxDockGap() int {
	return 1
}

// boxDockLines is a docked component in the composer's box, with its title on the border.
func (s *session) boxDockLines(o fe.Overlay, width int) dialog.Block {
	block := dialog.Docked(s.colors.raised, o, max(0, width-boxBorders))
	title, _ := dialog.LiftedTitle(o.Lines)

	body := block.Lines
	for len(body) > 0 && strings.TrimSpace(ansi.Strip(body[len(body)-1])) == "" {
		body = body[:len(body)-1]
	}

	block.Lines = s.boxAround(append(slices.Clone(body), ""), title, width)

	return block
}

// boxAround draws rows in the composer's box, width cells wide, with the status row under it.
func (s *session) boxAround(rows []string, title string, width int) []string {
	foot := s.currentFooter()
	lines := make([]string, 0, len(rows)+boxBorders+s.statusRows())
	lines = append(lines, s.boxTop(width, title))

	for _, row := range rows {
		lines = append(lines, s.boxed(row, width))
	}

	lines = append(lines, s.boxControls(foot, layout.Rect{W: width}, false))
	if s.statusRows() > 0 {
		lines = append(lines, s.boxStatus(foot, layout.Rect{W: width}, false))
	}

	return lines
}
