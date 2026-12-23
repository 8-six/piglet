package background

// The running background jobs as a status line, which Piglin's frontend counts on the box around the composer.

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/jobs"
)

const statusKey = "pig-background"

// The jobs of the one running extension, shared by its tool and its session hooks.
var (
	jobsMu   sync.Mutex               //nolint:gochecknoglobals // guards commands and registry
	commands = map[*jobs.Job]string{} //nolint:gochecknoglobals // the command each job runs
	registry *jobs.Registry           //nolint:gochecknoglobals // the session's registry, set on session start
)

// remember keeps the command a job runs, for the status line.
func remember(job *jobs.Job, command string) {
	jobsMu.Lock()
	defer jobsMu.Unlock()

	commands[job] = command
}

func commandOf(job *jobs.Job) string {
	jobsMu.Lock()
	defer jobsMu.Unlock()

	return commands[job]
}

// publishJobs publishes the background jobs. It sets "bg: 2 jobs · sleep 90, make test" while some run and clears it
// when none does.
func publishJobs(ctx sdk.Context, r *jobs.Registry) {
	jobsMu.Lock()
	if r != nil {
		registry = r
	}

	r = registry

	var running []string

	if r != nil {
		for _, job := range r.List() {
			s := job.Snapshot()
			if s.Running && s.Background {
				running = append(running, firstLine(commands[job]))
			}
		}
	}

	report := jobReport(r)
	jobsMu.Unlock()

	_ = ctx.Events().Emit(JobsChannel, report) // best effort: only the frontend's page of the jobs reads it

	if len(running) == 0 {
		ctx.SetStatus(statusKey, "")

		return
	}

	noun := "job"
	if len(running) > 1 {
		noun = "jobs"
	}

	ctx.SetStatus(statusKey, fmt.Sprintf("bg: %d %s · %s", len(running), noun, strings.Join(running, ", ")))
}

// Channels on the event bus. The piglin-core extension relays the jobs into the live state.
const (
	// JobsChannel carries the background jobs, a list of [JobInfo].
	JobsChannel = "pig:jobs"
	// JobsRequest asks the extension to publish its jobs again.
	JobsRequest = "pig:jobs:request"
)

// JobInfo is one background job as published. Times are Unix milliseconds; Ended is 0 while it runs, and Exit is -1 for
// a job that a signal ended.
type JobInfo struct {
	ID      string `json:"id"`
	Command string `json:"command"`
	Log     string `json:"log"`
	Started int64  `json:"started"`
	Ended   int64  `json:"ended,omitempty"`
	Exit    int    `json:"exit"`
}

// jobReport is the background jobs of r, newest first. The caller holds jobsMu.
func jobReport(r *jobs.Registry) []JobInfo {
	out := []JobInfo{}

	if r == nil {
		return out
	}

	for _, job := range slices.Backward(r.List()) {
		s := job.Snapshot()
		if !s.Background {
			continue
		}

		info := JobInfo{
			ID: s.ID, Command: commands[job], Log: s.LogPath, Started: s.Started.UnixMilli(), Exit: s.ExitCode,
		}
		if !s.Running {
			info.Ended = s.Ended.UnixMilli()
		}

		out = append(out, info)
	}

	return out
}

func firstLine(command string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(command), "\n")

	return line
}
