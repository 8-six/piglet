package frontend

import (
	"slices"
	"time"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/modelpicker"
)

const (
	// providerPick is the kind of the chooser that connects and disconnects providers, and the value of the model
	// overlay's row that opens it.
	providerPick   = "providers"
	providersTitle = "Providers"
)

// providersRow is the last row of the unfiltered model overlay.
func providersRow() modelpicker.Entry {
	return modelpicker.Entry{Value: providerPick, Title: "Connect or manage providers"}
}

// providerEntries are the commands for the credentials.
func providerEntries(query string) []modelpicker.Entry {
	entries := []modelpicker.Entry{
		{Value: "/provider login", Title: "Connect a provider", Info: "/provider login"},
		{Value: "/provider logout", Title: "Disconnect a provider", Info: "/provider logout"},
	}

	return slices.DeleteFunc(entries, func(e modelpicker.Entry) bool {
		_, _, match := dialog.Fuzzy(e.Title, query)

		return !match
	})
}

// providersKey opens the providers on ctrl+n in the model overlay.
func (s *session) providersKey(key keys.Key) bool {
	if s.choose.kind != modelpicker.PickModel || !key.Char("n") || key.Shift || key.Alt {
		return false
	}

	s.turnChooser(providerPick)

	return true
}

// turnChooser shows another page of the open overlay. PiG's selector behind it stays.
func (s *session) turnChooser(kind string) {
	native := s.choose.native
	s.openChooser(kind)
	s.choose.native, s.choose.nested = native, kind == providerPick
}

// sendProvider runs a command of the providers page, which opens a dialog of PiG's, once PiG has finished the key and
// closed its own selector behind the overlay.
func (s *session) sendProvider(command string) {
	s.dismissNative()
	s.choose = chooser{}

	time.AfterFunc(dialogDelay, func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		switch {
		case s.closed:
		case s.takesCommands():
			s.env.Send(command)
		default:
			s.held = heldCommand{text: command, until: time.Now().Add(holdLife)}
		}
	})
}
