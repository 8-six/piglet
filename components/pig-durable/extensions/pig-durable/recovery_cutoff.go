package pigdurable

import (
	"slices"
	"strconv"
	"strings"

	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
)

// cutOff is the work a restart interrupted.
type cutOff struct {
	agents, jobs []journal.Record
	goal         string // the active goal's objective
	turn         bool
}

// empty reports whether nothing was interrupted.
func (c cutOff) empty() bool {
	return len(c.agents) == 0 && len(c.jobs) == 0 && c.goal == "" && !c.turn
}

// summary names what was interrupted, such as "2 subagents, 1 bash job, the goal".
func (c cutOff) summary() string {
	var parts []string

	count := func(n int, noun string) {
		if n == 0 {
			return
		}

		if n > 1 {
			noun += "s"
		}

		parts = append(parts, strconv.Itoa(n)+" "+noun)
	}

	count(len(c.agents), "subagent")
	count(len(c.jobs), "bash job")

	if c.goal != "" {
		parts = append(parts, "the goal")
	}

	if c.turn {
		parts = append(parts, "the last turn")
	}

	return strings.Join(parts, ", ")
}

// notice is what the model is told on resume: the subagents continuing, the jobs that were lost and the cut turn.
func (c cutOff) notice(lost []string) string {
	lines := []string{"A restart interrupted this session."}

	for _, r := range c.agents {
		lines = append(lines, "Subagent "+r.ID+" is being resumed in the background and reports when it ends.")
	}

	if len(lost) > 0 {
		lines = append(lines, "These jobs were not run again. Check what they did before you repeat them:")
		lines = append(lines, lost...)
	}

	if c.turn {
		lines = append(lines, "Your last turn was cut off. A tool call without a result may have partly run: "+
			"check before repeating it, then carry on.")
	}

	return strings.Join(lines, "\n")
}

// details is what the card of the resume notice shows.
func (c cutOff) details() map[string]any {
	agentRows := make([]any, 0, len(c.agents))
	for _, r := range c.agents {
		agentRows = append(agentRows, map[string]any{detailID: r.ID, detailMode: r.Agent.Mode})
	}

	jobRows := make([]any, 0, len(c.jobs))
	for _, r := range c.jobs {
		jobRows = append(jobRows, map[string]any{detailID: r.ID, detailCommand: r.Job.Command, detailLog: r.Job.Log})
	}

	return map[string]any{detailResumed: c.summary(), detailAgents: agentRows, detailJobs: jobRows, detailTurn: c.turn}
}

// interrupted is what state and the goal show as unfinished.
func interrupted(state journal.State, goalText string) cutOff {
	c := cutOff{goal: goalText, turn: state.TurnRunning}

	for _, r := range state.Agents {
		if r.Unfinished() {
			c.agents = append(c.agents, r)
		}
	}

	for _, r := range state.Jobs {
		if r.Unfinished() {
			c.jobs = append(c.jobs, r)
		}
	}

	return c
}

// disowned closes the unfinished work a fork copied from its parent's records: the work is the parent's, so opening
// the fork again must not offer it.
func disowned(state journal.State) []journal.Record {
	var out []journal.Record

	for _, r := range slices.Concat(state.Agents, state.Jobs) {
		if r.Unfinished() {
			r.Status = journal.StatusStopped
			out = append(out, r)
		}
	}

	if state.TurnRunning {
		out = append(out, journal.Record{Kind: journal.KindTurn, Status: journal.StatusDone})
	}

	return out
}
