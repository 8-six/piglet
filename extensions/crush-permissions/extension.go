// Package crushpermissions is the crush-permissions extension of pig-crush: the permission gate, after pigpen's
// permissions component: allow, ask and deny rules over each tool call of the main session, in pigpen's file format,
// with an approval dialog the frontend draws as Crush's. crush-agents keeps its own rules for its modes and subagents.
package crushpermissions

import (
	"github.com/MichaelKinsy/PiG/extensions/sdk"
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

// Settings bus channels, shared by every page the crush extension relays.
const (
	settingsChannel = "pig-crush:settings"
	settingsRequest = "pig-crush:settings:request"
)

// announce publishes the settings page, now and whenever the pages are asked for again.
func (g *gate) announce(ctx sdk.Context) {
	page := settingsPage(g.file())

	g.once.Do(func() {
		_, _ = ctx.Events().On(settingsRequest, func(ctx sdk.Context, _ any) error {
			return ctx.Events().Emit(settingsChannel, page)
		})
	})

	_ = ctx.Events().Emit(settingsChannel, page)
}

func settingsPage(file string) map[string]any {
	field := func(key, label, kind string, def any, help string) map[string]any {
		return map[string]any{"key": key, "label": label, "type": kind, "default": def, "help": help}
	}

	return map[string]any{
		"id": "crush-permissions", "title": "Permissions", "order": pageOrder, "file": file,
		"note": "Saved to " + file + ". Rules go in its \"permission\" map, in pigpen's format: a tool, or a tool " +
			"with wildcard patterns over its command or path, set to allow, ask or deny; the last matching rule wins.",
		"groups": []any{map[string]any{"title": "Permissions", "fields": []any{
			field("enabled", "Permission rules", "bool", false, "Check each tool call against the rules."),
			field("yoloMode", "Yolo mode", "bool", false, "Allow what the rules would ask about."),
			field("permission.*", "Default", "string", "", "allow, ask or deny for a call no rule names; empty allows."),
		}}},
	}
}

const pageOrder = 45 // before Checkpoints
