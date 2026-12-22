package background

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/jobs"
	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
)

// Module is the registered background jobs, as recovery after a restart uses them.
type Module struct {
	jobs    *jobs.Registry
	gate    *journal.Gate
	isChild func(sdk.Context) bool
}

// Restore sends the session, without starting a turn, the reports of the jobs that finished but never reached it.
func (m *Module) Restore(ctx sdk.Context, state journal.State) error {
	var errs []error

	for _, r := range state.Jobs {
		if !r.Unfinished() && r.Status == journal.StatusDone && !state.Delivered(delivery(r.ID)) {
			errs = append(errs, sendReport(ctx, r.ID, r.Job.Exit, r.Job.Log, false))
		}
	}

	return errors.Join(errs...)
}

// Lose records the cut-off jobs as lost and describes each in one line. A job is never run again: its command may have
// done half its work.
func (m *Module) Lose(ctx sdk.Context, records []journal.Record) ([]string, error) {
	lines := make([]string, 0, len(records))

	errs := make([]error, 0, len(records))

	for _, r := range records {
		line := fmt.Sprintf("bash job %s: %s (log %s)", r.ID, firstLine(r.Job.Command), r.Job.Log)
		if alive(r.Job.PID, r.Job.Command) {
			line += fmt.Sprintf(", its process %d is still running", r.Job.PID)
		}

		lines = append(lines, line)

		r.Status = journal.StatusLost
		errs = append(errs, ctx.AppendEntry(journal.EntryType, r))
	}

	return lines, errors.Join(errs...)
}

// record saves a job's state in the session.
func (m *Module) record(ctx sdk.Context, job *jobs.Job, command, status string) {
	defer func() { _ = recover() }() // the session was replaced or reloaded: nothing to write to

	if m.gate.Closed() {
		return
	}

	s := job.Snapshot()
	record := journal.Record{
		Kind: journal.KindJob, ID: job.ID, Status: status,
		Job: &journal.Job{Command: command, Log: job.LogPath, PID: job.PID(), Exit: s.ExitCode},
	}

	_ = ctx.AppendEntry(journal.EntryType, record) // a job that cannot be saved still runs; only a restart loses it
}

// delivery is how a job's report starts.
func delivery(id string) string { return "Bash job " + id + " finished" }

// alive reports whether the process pid still runs command, so that a reused process ID is not taken for the job.
func alive(pid int, command string) bool {
	if pid <= 0 {
		return false
	}

	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return false
	}

	cmdline := strings.ReplaceAll(strings.TrimRight(string(raw), "\x00"), "\x00", " ")

	return cmdline != "" && (strings.Contains(cmdline, command) || strings.HasSuffix(command, cmdline))
}
