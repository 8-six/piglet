package frontend

import (
	"slices"
	"strconv"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/modelpicker"
	"github.com/8-six/piglin/frontend/settings"
)

// pinnedGroup is the header of the pinned models, which come before the providers.
const pinnedGroup = "Pinned"

// modelRows puts a header before each provider's models and drops the models of the closed ones. The order of the
// models, which cycling follows, stays.
func modelRows(entries []modelpicker.Entry, closed []string) []modelpicker.Entry {
	var rows []modelpicker.Entry

	for from := 0; from < len(entries); {
		group, to := groupOf(entries[from]), from+1
		for to < len(entries) && groupOf(entries[to]) == group {
			to++
		}

		models := entries[from:to]
		header := modelpicker.Entry{
			Title: group, Header: true, Fold: dialog.FoldOpen, Info: strconv.Itoa(len(models)),
		}

		if slices.Contains(closed, group) {
			header.Fold = dialog.FoldClosed
			header.Current = slices.ContainsFunc(models, func(e modelpicker.Entry) bool { return e.Current })
			models = nil
		}

		rows = append(rows, groupGap(rows)...)
		rows = append(rows, header)
		rows = append(rows, models...)
		from = to
	}

	return rows
}

// groupOf is the header an entry sits under.
func groupOf(e modelpicker.Entry) string {
	if e.Tag == modelpicker.PinnedTag {
		return pinnedGroup
	}

	return e.Detail
}

// groupHeader is the index of the header above row at, or at itself when it is one, -1 for none.
func groupHeader(entries []modelpicker.Entry, at int) int {
	for i := min(at, len(entries)-1); i >= 0; i-- {
		if entries[i].Fold != dialog.FoldNone {
			return i
		}

		if entries[i].Header || entries[i].Value == providerPick {
			return -1
		}
	}

	return -1
}

// foldKey closes the highlighted model's provider on left and opens a closed one on right. While a filter is typed the
// arrows move its cursor.
func (s *session) foldKey(cmd dialog.Command, entries []modelpicker.Entry) bool {
	if s.choose.kind != modelpicker.PickModel || s.choose.filter.String() != "" {
		return false
	}

	at := groupHeader(entries, s.choose.selected)

	switch {
	case cmd != dialog.CmdLeft && cmd != dialog.CmdRight:
		return false
	case at >= 0 && (cmd == dialog.CmdLeft) == (entries[at].Fold == dialog.FoldOpen):
		s.toggleGroup(entries, at)
	default:
	}

	return true
}

// toggleGroup closes or opens the provider whose header is row at, in the settings file, and keeps the highlight there.
func (s *session) toggleGroup(entries []modelpicker.Entry, at int) {
	group := entries[at].Title

	saved := s.savePicks(func(cfg *settings.Settings) {
		cfg.ClosedProviders = modelpicker.Toggle(cfg.ClosedProviders, group)
	})
	if !saved {
		return
	}

	rows := s.entries()
	at = slices.IndexFunc(rows, func(e modelpicker.Entry) bool { return e.Header && e.Title == group })

	s.choose.selected = max(at, 0)
	if at >= 0 && rows[at].Label() {
		s.choose.selected++ // an open header takes no highlight
	}
}

// savePicks changes the pins or closed providers in the settings file and reports whether it could.
func (s *session) savePicks(change func(*settings.Settings)) bool {
	path := s.live.settingsPath(s.env.Getenv)
	if path == "" {
		s.showLevelToast("No settings file: the agent directory is unknown", fe.ToastError)

		return false
	}

	cfg := settings.Load(path)
	change(&cfg)

	err := settings.Write(path, cfg)
	if err != nil {
		s.showLevelToast("Cannot save the setting: "+err.Error(), fe.ToastError)

		return false
	}

	s.live.cfg.PinnedModels, s.live.cfg.ClosedProviders = cfg.PinnedModels, cfg.ClosedProviders

	return true
}
