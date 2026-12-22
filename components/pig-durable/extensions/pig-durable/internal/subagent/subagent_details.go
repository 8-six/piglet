package subagent

import "time"

// MessageType is the custom message type a finished run's report reaches the parent session as.
const MessageType = "pig-agents"

// The keys of a report message's details, which its card is drawn from.
const (
	DetailID      = "id"
	DetailMode    = "mode"
	DetailStatus  = "status"
	DetailSeconds = "seconds"
	DetailTurns   = "turns"
	DetailResult  = "result"
	DetailError   = "error"
)

// reportDetails is what the card of s's report shows; the message's content stays the model's.
func reportDetails(s Snapshot) map[string]any {
	details := map[string]any{
		DetailID: s.ID, DetailMode: s.Mode, DetailStatus: string(s.Status), DetailTurns: s.Turns,
		DetailSeconds: int(s.Elapsed(time.Now()).Round(time.Second).Seconds()),
		DetailResult:  cutRunes(s.Result, notificationLimit),
	}
	if s.Err != nil {
		details[DetailError] = s.Err.Error()
	}

	return details
}
