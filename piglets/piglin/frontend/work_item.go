package frontend

import (
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/agents"
	"github.com/8-six/piglin/frontend/jobs"
)

// openDetail shows the page of the item under the cursor. It stays on that item when newer ones come in.
func (s *session) openDetail() {
	s.workItem = ""

	if r, ok := s.shownRun(); ok {
		s.workItem = r.ID
	} else if j, ok := s.shownJob(); ok {
		s.workItem = j.ID
	}

	s.workDetail, s.workTop = true, 0
}

// shownRun is the subagent the work card is on: the one of the details page, else the one under the cursor.
func (s *session) shownRun() (agents.Run, bool) {
	data := s.live.view().Agents
	if s.page() != pageAgents || data == nil {
		return agents.Run{}, false
	}

	at := s.shownAt(len(data.Runs), func(i int) bool { return data.Runs[i].ID == s.workItem })
	if at < 0 {
		return agents.Run{}, false
	}

	return data.Runs[at], true
}

// shownJob is the background job the work card is on.
func (s *session) shownJob() (jobs.Job, bool) {
	if s.page() != pageJobs {
		return jobs.Job{}, false
	}

	list := s.live.view().Jobs

	at := s.shownAt(len(list), func(i int) bool { return list[i].ID == s.workItem })
	if at < 0 {
		return jobs.Job{}, false
	}

	return list[at], true
}

// shownAt is the index of the item the work card is on among n, -1 for none.
func (s *session) shownAt(n int, is func(i int) bool) int {
	if !s.workDetail {
		return min(s.workSel, n-1)
	}

	for i := range n {
		if is(i) {
			return i
		}
	}

	return -1
}

// stopCommand is the command that stops the item the work card is on, "" when it does not run.
func (s *session) stopCommand() string {
	if r, ok := s.shownRun(); ok && r.Live() {
		return "/agent-stop " + r.ID
	}

	if j, ok := s.shownJob(); ok && j.Live() {
		return "/bg stop " + j.ID
	}

	return ""
}

// stopWork stops the item the work card is on; its row says so once it ended.
func (s *session) stopWork() {
	command := s.stopCommand()
	if s.takesCommands() {
		s.showLevelToast("Stopping", fe.ToastInfo)
	}

	s.sendCommand(command)
}
