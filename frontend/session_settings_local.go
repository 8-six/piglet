package frontend

import (
	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/settings"
)

// localSettingsID names the settings view the frontend opens itself. PiG opens its own settings list only from its
// /settings command or key, and Env.Send of that command leaves the list without input, so ctrl+, and the commands
// overlay open this one: the same tabbed dialog with PiG's rows left out, starting on the Crush tab.
const localSettingsID = "crush.settings"

// openSettings shows the tabbed settings dialog on its Crush tab.
func (s *session) openSettings() {
	s.localSettings = true
	s.picker.filter, s.picker.node = editor.NewField(""), ""
	s.picker.set = settingsUI{
		node: localSettingsID, tab: settings.TabCrush, picked: map[string]string{}, pending: map[string]pendingValue{},
	}
	s.clearHover()
	s.mouse.clearSelection()
}

// localSettingsNode is the node the dialog is drawn from while it is open: no PiG rows, and a query that follows the
// filter field, which only this view edits.
func (s *session) localSettingsNode() fe.Settings {
	return fe.Settings{Searchable: true, Query: s.picker.filter.String()}
}

// actLocal carries out an action on the local settings view; nothing else it can be asked is PiG's to do.
func (s *session) actLocal(action fe.Action) {
	if action.Kind == fe.Dismiss {
		s.localSettings = false
	}
}
