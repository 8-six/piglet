package style

// The one status icon set: every screen picks a glyph and colour from the real status through [Status].
const (
	StatusSuccessGlyph = "✓" // done, completed, ready, available
	StatusFailedGlyph  = "×" // failed, denied, error
	StatusWarningGlyph = "!" // warning, blocked, dismissed, paused
	StatusRunningGlyph = Spinner
	StatusCurrentGlyph = "●" // active or current
	StatusPendingGlyph = "○" // pending, queued, idle or inactive
)

// StatusSpec is the glyph and token colour for one status.
type StatusSpec struct {
	Glyph string
	Token Token
}

// Status maps a real status string to the shared icon set and its colour, so callers never guess from whether a call
// returned.
func Status(status string) StatusSpec {
	spec := StatusSpec{StatusPendingGlyph, TextMuted}

	switch status {
	case "done", "completed", "success", "ready", "available", "pass", "passed":
		spec = StatusSpec{StatusSuccessGlyph, Success}
	case "failed", "error", "denied", "rejected", "budget-exhausted":
		spec = StatusSpec{StatusFailedGlyph, Error}
	case "cancelled", "canceled", "interrupted", "stopped", "warning", "blocked", "dismissed", "paused", "queued":
		spec = StatusSpec{StatusWarningGlyph, Warning}
	case "running", "in_progress", "starting", "working", "loading":
		spec = StatusSpec{StatusRunningGlyph, Info}
	case "active", "current":
		spec = StatusSpec{StatusCurrentGlyph, Info}
	case "inactive", "idle", "pending", "waiting", "unknown":
		spec = StatusSpec{StatusPendingGlyph, TextMuted}
	default:
	}

	return spec
}
