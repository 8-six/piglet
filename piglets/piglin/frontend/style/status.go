package style

import "github.com/8-six/piglin/extensions/pig-kit/icon"

// StatusSpec is the glyph and token colour for one status.
type StatusSpec struct {
	Glyph string
	Token Token
}

// Status maps a status string to its icon and color.
func Status(status string) StatusSpec {
	spec := StatusSpec{icon.Pending.String(), TextMuted}

	switch status {
	case "done", "completed", "success", "ready", "available", "pass", "passed":
		spec = StatusSpec{icon.Done.String(), Success}
	case "failed", "error", "denied", "rejected", "budget-exhausted":
		spec = StatusSpec{icon.Failed.String(), Danger}
	case "cancelled", "canceled", "interrupted", "stopped", "warning", "blocked", "dismissed", "paused", "queued":
		spec = StatusSpec{icon.Warning.String(), Warning}
	case "running", "in_progress", "starting", "working", "loading":
		spec = StatusSpec{icon.Running.String(), Accent}
	case "active", "current":
		spec = StatusSpec{icon.Current.String(), Accent}
	case "inactive", "idle", "pending", "waiting", "unknown":
		spec = StatusSpec{icon.Pending.String(), TextMuted}
	default:
	}

	return spec
}
