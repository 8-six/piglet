// Package crushpermissions is the crush-permissions extension of pig-crush: the permission gate, after pigpen's
// permissions component: allow, ask and deny rules over each tool call of the main session, in pigpen's file format,
// with an approval dialog the frontend draws as Crush's. crush-agents keeps its own rules for its modes and subagents.
package crushpermissions

import (
	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// Extension is the factory PiG calls. It registers the gate and its settings page. Without an agent directory there is
// no policy file and nothing is gated.
func Extension() *sdk.Extension {
	e := sdk.New("crush-permissions")

	g := &gate{}

	e.OnEvent(sdk.EventToolCall, g.toolCall)
	e.OnEvent(sdk.EventSessionStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		g.reset()

		if g.file() != "" {
			g.announce(ctx)
		}

		return nil, nil //nolint:nilnil // PiG handler
	})

	return e
}

// announce publishes the settings page, now and whenever the pages are asked for again.
func (g *gate) announce(ctx sdk.Context) {
	g.pages.Announce(ctx, settingsPage(g.file()))
}

func settingsPage(file string) settingspage.Tab {
	field := func(key, label, kind string, def any, help string) settingspage.Field {
		return settingspage.Field{Key: key, Label: label, Type: kind, Default: def, Help: help}
	}

	return settingspage.Tab{
		ID: "crush-permissions", Title: "Permissions", Order: pageOrder, File: file,
		Note: "Saved to " + file + ". Rules go in its \"permission\" map, in pigpen's format: a tool, or a tool " +
			"with wildcard patterns over its command or path, set to allow, ask or deny; the last matching rule wins. " +
			"A convenience, not a sandbox: docs/ref/permissions.md lists what a rule cannot catch.",
		Groups: []settingspage.Group{{Title: "Permissions", Fields: []settingspage.Field{
			field("enabled", "Permission rules", "bool", false, "Check each tool call against the rules."),
			field("yoloMode", "Yolo mode", "bool", false, "Allow what the rules would ask about."),
			field("permission.*", "Default", "string", "", "allow, ask or deny for a call no rule names; empty allows."),
		}}},
	}
}

const pageOrder = 45 // before Checkpoints
