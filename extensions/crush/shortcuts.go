package crush

import "github.com/MichaelKinsy/PiG/extensions/sdk"

// overlayShortcuts are the extra keys that open an overlay. PiG's own overlays (its /settings, tree and model selector)
// cannot be opened from an extension, and Env.Send leaves them without input, so these open pig-crush's own: the
// extension dialogs of the settings picker and /sessions. They need the kitty keyboard protocol and are not in the help
// row.
//
//nolint:gochecknoglobals // the shortcut table
var overlayShortcuts = map[string]struct {
	description string
	run         sdk.CommandFunc
}{
	"ctrl+,":       {"Open the Crush settings", settingsCommand},
	"ctrl+shift+j": {"Open the session list", sessionsCommand},
}
