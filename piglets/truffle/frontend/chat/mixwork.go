package chat

// Live state for the tool cards: a subagent or background job that started in the background shows as running until
// the frontend reports it ended.

import (
	"maps"
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

// liveWork is what the frontend knows about work started in the background.
type liveWork struct {
	runs map[string]string // subagent id to its status
	jobs []string          // the commands of the background jobs that still run
}

// SetWork tells the chat the status of each subagent by id and the commands of the background jobs that still run;
// the cards of background work are drawn again when either changes.
func (c *Chat) SetWork(runs map[string]string, jobs []string) {
	if maps.Equal(runs, c.work.runs) && slices.Equal(jobs, c.work.jobs) {
		return
	}

	// A card changes when its work is known before the update or after it: a job that ends drops out of the list.
	was := make([]string, len(c.entries))

	for i := range c.entries {
		if card, ok := c.entries[i].node.(fe.ToolCard); ok {
			was[i] = c.backgroundStatus(card)
		}
	}

	c.work = liveWork{runs: maps.Clone(runs), jobs: slices.Clone(jobs)}

	for i := range c.entries {
		if card, ok := c.entries[i].node.(fe.ToolCard); ok && (was[i] != "" || c.backgroundStatus(card) != "") {
			c.entries[i].lines = nil
		}
	}
}

// backgroundStatus is the status of the subagent or background job a finished card started, "" when the card started
// none or its work is unknown: "running" while it runs, else the subagent's own status or "done".
func (c *Chat) backgroundStatus(card fe.ToolCard) string {
	if card.Status != fe.ToolDone {
		return ""
	}

	output := strings.TrimSpace(ansi.Strip(card.Output))

	if m := startedAgent.FindStringSubmatch(output); m != nil {
		status, ok := c.work.runs[m[1]]
		if !ok {
			return ""
		}

		return status
	}

	if startedJob.MatchString(output) {
		if slices.Contains(c.work.jobs, strings.TrimSpace(summarize(card).target)) {
			return statusRunning
		}

		return ""
	}

	return ""
}

// mixCardStatus is the card's status, or the status of the work it started in the background.
func (c *Chat) mixCardStatus(card fe.ToolCard) string {
	if c.interrupted(card) {
		return statusInterrupted
	}

	if status := c.backgroundStatus(card); status != "" {
		return status
	}

	return toolStatus(card)
}
