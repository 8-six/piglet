package chat

// Background work shows as running until reported done.

import (
	"maps"
	"regexp"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

// SetWork updates the subagents and jobs, each by ID with its status or "exit N", and redraws their cards.
func (c *Chat) SetWork(work map[string]string) {
	if maps.Equal(work, c.work) {
		return
	}

	// A card changes when its work is known before the update or after it: old work drops out of the list.
	was := make([]string, len(c.entries))

	for i := range c.entries {
		if card, ok := c.entries[i].node.(fe.ToolCard); ok {
			was[i] = c.backgroundStatus(card)
		}
	}

	c.work = maps.Clone(work)

	for i := range c.entries {
		if card, ok := c.entries[i].node.(fe.ToolCard); ok && (was[i] != "" || c.backgroundStatus(card) != "") {
			c.entries[i].lines = nil
		}
	}
}

// backgroundStatus is the state of the work a card started, "" if none. Every frame of an animation asks for each card.
func (c *Chat) backgroundStatus(card fe.ToolCard) string {
	if card.Status != fe.ToolDone || len(c.work) == 0 {
		return ""
	}

	output := strings.TrimSpace(card.Output)

	for _, started := range []*regexp.Regexp{startedAgent, startedJob} {
		if m := started.FindStringSubmatch(output); m != nil {
			return c.work[m[1]]
		}
	}

	return ""
}

// exitPrefix starts the status of a job that failed, "exit 3".
const exitPrefix = "exit "

// mixCardStatus is the card's status, or the status of the work it started in the background.
func (c *Chat) mixCardStatus(card fe.ToolCard) string {
	if c.interrupted(card) {
		return statusInterrupted
	}

	status := c.backgroundStatus(card)
	if strings.HasPrefix(status, exitPrefix) {
		return statusFailed
	}

	if status != "" {
		return status
	}

	return toolStatus(card)
}
