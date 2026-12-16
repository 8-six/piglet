package crush

import "github.com/Pi-in-Go/PiG/extensions/sdk"

// overlayShortcuts are the extra keys that open an overlay. PiG's own overlays (its /settings, tree and model selector)
// cannot be opened from an extension, and Env.Send leaves them without input, so this opens pig-crush's own extension
// dialog of the settings picker. It needs the kitty keyboard protocol and is not in the help row.
//
//nolint:gochecknoglobals // the shortcut table
var overlayShortcuts = map[string]struct {
	description string
	run         sdk.CommandFunc
}{
	"ctrl+,": {"Open the Crush settings", settingsCommand},
}
