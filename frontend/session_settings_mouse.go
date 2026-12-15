package frontend

import (
	"strconv"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/dialog"
)

// settingsClick acts on a click in the settings dialog: a tab label, or a row (a second click changes it).
func (s *session) settingsClick(tabHit int, row string, count int) bool {
	id, node, ok := s.pickerNode()
	set, isSettings := node.(fe.Settings)

	if !ok || !isSettings {
		return false
	}

	tabs := s.settingsTabs(set)
	st := s.settingsState(id, tabs)

	if tabHit >= 0 {
		st.tab, st.onTabs = tabs[min(tabHit, len(tabs)-1)].name, false
		st.edit = nil

		return true
	}

	tab, _ := st.view(tabs)

	at, err := strconv.Atoi(row)
	if err != nil || at < 0 || at >= len(tab.rows) || tab.rows[at].header {
		return false
	}

	st.picked[tab.name], st.onTabs, st.edit = tab.rows[at].id, false, nil

	if count > 1 {
		s.activate(id, st, tab.rows[at], 0)
	}

	return true
}

// pickerClick acts on a click in a dialog the frontend owns and reports whether it took it.
func (s *session) pickerClick(p pane, at mousePoint, count int) bool {
	if p.id.kind != paneModal || s.viewerOpen() {
		return false
	}

	block := s.mouse.blocks[p.id.index]

	tab, err := strconv.Atoi(s.hotName(at, kindTab))
	if err == nil {
		return s.settingsClick(tab, "", count)
	}

	if block.List == nil || block.List.Node != "" {
		return false
	}

	s.settingsClick(-1, s.hotName(at, kindRow), count)

	return true
}

// settingsWheel moves the picked row by delta rows.
func (s *session) settingsWheel(delta int) {
	id, node, ok := s.pickerNode()
	set, isSettings := node.(fe.Settings)

	if !ok || !isSettings {
		return
	}

	tabs := s.settingsTabs(set)
	st := s.settingsState(id, tabs)
	tab, at := st.view(tabs)

	cmd := dialog.CmdDown
	if delta < 0 {
		cmd = dialog.CmdUp
	}

	for range max(delta, -delta) {
		s.settingsMove(st, tab, at, cmd)
		tab, at = st.view(tabs)
	}
}
