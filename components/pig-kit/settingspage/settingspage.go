// Package settingspage publishes an extension's page in the frontend's /settings.
package settingspage

import (
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// The bus channels of the settings pages.
const (
	// Channel carries a [Tab] to piglin-core, which writes it into the live file the frontend reads.
	Channel = "pig:settings"
	// Request asks every extension to publish its page again, as piglin-core may subscribe after it started.
	Request = "pig:settings:request"
)

// TasksTitle is the title that the pages of goals, resumed work and background jobs share. Pages with one title
// make one tab.
const TasksTitle = "Tasks"

// Tab is a settings page.
type Tab struct {
	// ID identifies the page.
	ID string `json:"id"`
	// Title names the page.
	Title string `json:"title"`
	// Order places the page among the settings tabs.
	Order int `json:"order"`
	// File names the settings file.
	File string `json:"file"`
	// Note explains how the settings apply.
	Note string `json:"note,omitempty"`
	// Project names the workspace settings file, when there is one.
	Project string `json:"project,omitempty"`
	// Groups holds the settings, in groups.
	Groups []Group `json:"groups"`
}

// Group is a titled group of fields.
type Group struct {
	// Title names the group.
	Title string `json:"title"`
	// Fields holds the settings in the group.
	Fields []Field `json:"fields"`
}

// Field is one setting.
type Field struct {
	// Key names the setting in the file, dotted for a nested key.
	Key string `json:"key"`
	// Label describes the setting.
	Label string `json:"label"`
	// Help explains the setting.
	Help string `json:"help"`
	// Type selects the field editor.
	Type string `json:"type"`
	// Min and Max bound a number, and Step is how far one key press moves it.
	Min  int `json:"min,omitempty"`
	Max  int `json:"max,omitempty"`
	Step int `json:"step,omitempty"`
	// Unit labels a number's value, such as seconds, jobs or tokens.
	Unit string `json:"unit,omitempty"`
	// Zero is the word that shows for 0, such as unlimited.
	Zero string `json:"zero,omitempty"`
	// Default is the value used when the setting is absent.
	Default any `json:"default"`
}

// Announcer publishes an extension's page now and whenever the pages are asked for again; the zero value is ready.
type Announcer struct {
	once sync.Once  // subscribes to Request once
	mu   sync.Mutex // guards page
	page Tab
}

// Announce publishes page and keeps it for the next request.
func (a *Announcer) Announce(ctx sdk.Context, page Tab) {
	a.mu.Lock()
	a.page = page
	a.mu.Unlock()

	a.once.Do(func() {
		// Events are best effort; without the bus the panel stays empty.
		_, _ = ctx.Events().On(Request, func(ctx sdk.Context, _ any) error {
			return ctx.Events().Emit(Channel, a.current())
		})
	})

	_ = ctx.Events().Emit(Channel, page) // events are best effort; without the bus the panel stays empty
}

func (a *Announcer) current() Tab {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.page
}
