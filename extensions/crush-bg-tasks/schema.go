package crushbash

import (
	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
)

// MessageType identifies the completion messages the extension sends to the session.
const MessageType = "crush-bg-tasks"

// Tab is the settings page's schema, [settingspage.Tab].
type Tab = settingspage.Tab

// TabGroup is a titled group of settings, [settingspage.Group].
type TabGroup = settingspage.Group

// TabField is one setting, [settingspage.Field].
type TabField = settingspage.Field
