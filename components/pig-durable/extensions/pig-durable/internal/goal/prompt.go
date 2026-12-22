package goal

import (
	"fmt"
)

// goalPrompt is the message that starts a goal and every continuation: objective, status, usage and the contract.
func goalPrompt(state State) string {
	return fmt.Sprintf(
		"Goal: %s\nStatus: %s\nTurns: %d/%d\nTokens: %d/%d\n\n"+
			"Continue working toward the goal until it is fully achieved. When it is fully achieved, call the %s tool "+
			"with action \"complete\". If you are blocked, call the %s tool with action \"blocked\" and a short reason. "+
			"Never change or request new permissions to reach the goal.",
		state.Text, state.Status, state.Turns, state.MaxTurns, state.Tokens, state.MaxTokens, ToolName, ToolName,
	)
}

// summary is the human and model readable state of a goal.
func summary(state State) string {
	if state.Status == "" {
		return "No goal set."
	}

	if state.Status == statusCleared {
		return "Goal cleared."
	}

	out := fmt.Sprintf("Goal: %s\nStatus: %s\nTurns: %d/%d\nTokens: %d/%d",
		state.Text, state.Status, state.Turns, state.MaxTurns, state.Tokens, state.MaxTokens)

	if state.StopReason != "" {
		out += "\nStop reason: " + state.StopReason
	}

	if state.Reason != "" {
		out += " (" + state.Reason + ")"
	}

	return out
}
