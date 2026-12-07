package crushclaudeagent

import (
	"errors"
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

const (
	// FastCommand is the command that toggles Claude Code's fast mode for the session.
	FastCommand     = "claude-fast"
	fastDescription = "Toggle Claude Code fast mode for this session (on|off)"
)

// errFastUsage is what /claude-fast answers to an argument that is neither on nor off.
var errFastUsage = errors.New("usage: /claude-fast [on|off]")

// fastCommand is /claude-fast [on|off]; without an argument it toggles.
func fastCommand(a *app) sdk.CommandFunc {
	return func(ctx sdk.Context, args string) error {
		h := host{ctx}

		switch strings.TrimSpace(args) {
		case "":
			a.bridge.SetFastMode(h, !a.bridge.FastMode())
		case "on":
			a.bridge.SetFastMode(h, true)
		case "off":
			a.bridge.SetFastMode(h, false)
		default:
			return errFastUsage
		}

		state := "off"
		if a.bridge.FastMode() {
			state = "on (from the next turn, on models that support it)"
		}

		h.Notify("Claude fast mode "+state, "info")
		a.publishState(ctx)

		return nil
	}
}
